// Package install 实现扩展包的安装与卸载流水线。
//
// 安装顺序刻意设计为「先落盘、后落库」：文件系统写入失败时数据库没有
// 任何记录；数据库写入失败时回滚已落盘的版本目录，避免出现孤儿扩展。
package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/aicore-labs/ext/bundle"
	"github.com/aicore-labs/ext/manifest"
	"github.com/aicore-labs/ext/registry"
	"github.com/aicore-labs/ext/signature"
)

var (
	// ErrEnabled 表示启用中的扩展不允许安装、卸载或覆盖。
	ErrEnabled = errors.New("extension: enabled extension cannot be modified")
	// ErrVersionExists 表示目标版本目录已存在。
	ErrVersionExists = errors.New("extension: version already installed")
	// ErrIncompatible 表示扩展与当前宿主版本或平台不兼容。
	ErrIncompatible = errors.New("extension: incompatible with this host")
)

// Options 是安装器的依赖。
type Options struct {
	// Store 保存扩展与版本记录。
	Store registry.Store
	// Root 是扩展代码根目录（<dataDir>/extensions）。
	Root string
	// DataRoot 是扩展数据根目录（<dataDir>/extension-data）。
	DataRoot string
	// Now 返回当前时间；为空时使用 time.Now。
	Now func() time.Time
	// Limits 覆盖默认解包限额。
	Limits bundle.Limits
	// HostVersion 是宿主版本，用于校验 engines.agentStudio；为空时跳过。
	HostVersion string
	// GOOS/GOARCH 覆盖平台判断（测试用）；为空时使用当前平台。
	GOOS   string
	GOARCH string
	// Verify 在 manifest 与包内文件校验后执行（签名/发布者校验）；可为空。
	Verify func(packageRoot string, item manifest.Manifest) error
	// SignatureKeys 是发布者公钥信任列表（publisher→base64 Ed25519）；为空时跳过签名校验。
	SignatureKeys map[string]string
}

// Installer 负责扩展包的解包、校验与落库。
type Installer struct {
	store         registry.Store
	root          string
	dataRoot      string
	now           func() time.Time
	limits        bundle.Limits
	hostVersion   string
	goos          string
	goarch        string
	verify        func(packageRoot string, item manifest.Manifest) error
	signatureKeys map[string]string
	mu            sync.Mutex
}

// New 创建安装器。
func New(options Options) (*Installer, error) {
	if options.Store == nil {
		return nil, fmt.Errorf("install: store is required")
	}
	if options.Root == "" {
		return nil, fmt.Errorf("install: root directory is required")
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	goos := options.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := options.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	return &Installer{
		store:         options.Store,
		root:          options.Root,
		dataRoot:      options.DataRoot,
		now:           now,
		limits:        options.Limits,
		hostVersion:   options.HostVersion,
		goos:          goos,
		goarch:        goarch,
		verify:        options.Verify,
		signatureKeys: copyKeys(options.SignatureKeys),
	}, nil
}

// Install 安装一个 zip 扩展包，返回落库后的扩展状态。
func (i *Installer) Install(ctx context.Context, zipPath string) (registry.Extension, error) {
	if zipPath == "" {
		return registry.Extension{}, fmt.Errorf("install: zip path is required")
	}

	i.mu.Lock()
	defer i.mu.Unlock()

	if err := os.MkdirAll(i.root, 0o755); err != nil {
		return registry.Extension{}, fmt.Errorf("install: create root %q: %w", i.root, err)
	}
	staging, err := os.MkdirTemp(i.root, ".staging-")
	if err != nil {
		return registry.Extension{}, fmt.Errorf("install: create staging: %w", err)
	}
	defer func() { _ = os.RemoveAll(staging) }()

	if err := bundle.ExtractZipWithLimits(zipPath, staging, i.limits); err != nil {
		return registry.Extension{}, err
	}

	item, packageRoot, err := LoadManifest(staging)
	if err != nil {
		return registry.Extension{}, err
	}
	if err := validatePackageFiles(item, packageRoot); err != nil {
		return registry.Extension{}, err
	}
	if err := i.checkCompatibility(item, packageRoot); err != nil {
		return registry.Extension{}, err
	}
	if err := signature.Verify(packageRoot, i.signatureKeys); err != nil {
		return registry.Extension{}, err
	}

	existing, err := i.store.Get(ctx, item.ID)
	switch {
	case err == nil:
		if existing.Enabled || activeState(existing.State) {
			return registry.Extension{}, fmt.Errorf("%w: %s", ErrEnabled, item.ID)
		}
	case errors.Is(err, registry.ErrNotFound):
	default:
		return registry.Extension{}, err
	}

	versionDir, err := i.versionDir(item.ID, item.Version)
	if err != nil {
		return registry.Extension{}, err
	}
	if _, statErr := os.Stat(versionDir); statErr == nil {
		return registry.Extension{}, fmt.Errorf("%w: %s@%s", ErrVersionExists, item.ID, item.Version)
	}

	digest, err := bundle.DigestFile(zipPath)
	if err != nil {
		return registry.Extension{}, err
	}
	manifestJSON, err := json.Marshal(item)
	if err != nil {
		return registry.Extension{}, fmt.Errorf("install: encode manifest: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(versionDir), 0o755); err != nil {
		return registry.Extension{}, fmt.Errorf("install: create version directory: %w", err)
	}
	if err := os.Rename(packageRoot, versionDir); err != nil {
		return registry.Extension{}, fmt.Errorf("install: move package into place: %w", err)
	}

	timestamp := i.timestamp()
	record := i.newExtension(item, timestamp)
	if err := i.store.SaveVersion(ctx, registry.Version{
		ExtensionID:  item.ID,
		Version:      item.Version,
		Digest:       digest,
		ManifestJSON: string(manifestJSON),
		Status:       "active",
		InstalledAt:  timestamp,
	}); err != nil {
		i.removeVersion(versionDir)
		return registry.Extension{}, err
	}
	if err := i.store.Save(ctx, record); err != nil {
		i.removeVersion(versionDir)
		return registry.Extension{}, err
	}
	return record, nil
}

// Uninstall 卸载扩展。
//
// 启用中的扩展必须先停用；数据目录默认保留，purgeData 为 true 时一并删除。
// 开发模式扩展只删除记录，不删除本地目录。
func (i *Installer) Uninstall(ctx context.Context, id string, purgeData bool) error {
	if id == "" {
		return fmt.Errorf("install: extension id is required")
	}

	i.mu.Lock()
	defer i.mu.Unlock()

	item, err := i.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if item.Enabled || activeState(item.State) {
		return fmt.Errorf("%w: %s", ErrEnabled, id)
	}

	if item.Source != registry.SourceDev {
		extensionDir, err := i.extensionDir(id)
		if err != nil {
			return err
		}
		if err := os.RemoveAll(extensionDir); err != nil {
			return fmt.Errorf("install: remove files of %s: %w", id, err)
		}
	}
	if purgeData && i.dataRoot != "" {
		dataDir := filepath.Join(i.dataRoot, id)
		if err := os.RemoveAll(dataDir); err != nil {
			return fmt.Errorf("install: remove data of %s: %w", id, err)
		}
	}
	return i.store.Delete(ctx, id)
}

// copyKeys 复制信任列表，避免调用方后续修改影响安装器。
func copyKeys(keys map[string]string) map[string]string {
	if len(keys) == 0 {
		return nil
	}
	copied := make(map[string]string, len(keys))
	for key, value := range keys {
		copied[key] = value
	}
	return copied
}

func (i *Installer) newExtension(item manifest.Manifest, timestamp string) registry.Extension {
	return registry.Extension{
		ID:            item.ID,
		Kind:          item.Kind,
		Type:          item.UI.Type,
		Name:          item.Name,
		ActiveVersion: item.Version,
		Enabled:       false,
		Source:        registry.SourceZip,
		Manifest:      item,
		State:         registry.StateInstalled,
		SidebarGroup:  sidebarGroup(item),
		SortOrder:     sidebarSort(item),
		DefaultMode:   item.UI.DefaultMode,
		LastMode:      item.UI.DefaultMode,
		Background:    item.Process != nil && item.Process.Background,
		InstalledAt:   timestamp,
		UpdatedAt:     timestamp,
	}
}

func (i *Installer) versionDir(id, version string) (string, error) {
	base, err := i.extensionDir(id)
	if err != nil {
		return "", err
	}
	target := filepath.Join(base, version)
	if !withinPath(i.root, target) {
		return "", fmt.Errorf("install: version path escapes root")
	}
	return target, nil
}

func (i *Installer) extensionDir(id string) (string, error) {
	if strings.ContainsAny(id, `/\`) || id == "." || id == ".." {
		return "", fmt.Errorf("install: invalid extension id %q", id)
	}
	target := filepath.Join(i.root, id)
	if !withinPath(i.root, target) {
		return "", fmt.Errorf("install: extension path escapes root")
	}
	return target, nil
}

func (i *Installer) removeVersion(directory string) {
	_ = os.RemoveAll(directory)
}

func (i *Installer) timestamp() string {
	return i.now().UTC().Format(time.RFC3339)
}

func sidebarSort(item manifest.Manifest) int {
	if item.UI.Sidebar == nil {
		return 0
	}
	return item.UI.Sidebar.Order
}

func sidebarGroup(item manifest.Manifest) string {
	if item.UI.Sidebar == nil {
		return ""
	}
	return item.UI.Sidebar.Group
}

func activeState(state string) bool {
	switch state {
	case registry.StateEnabled, registry.StateStarting, registry.StateRunning, registry.StateStopping:
		return true
	default:
		return false
	}
}

func validatePackageFiles(item manifest.Manifest, packageRoot string) error {
	if item.UI.Type == manifest.UITypeBundled {
		entry := filepath.Join(packageRoot, filepath.FromSlash(item.UI.Entry))
		if !withinPath(packageRoot, entry) {
			return fmt.Errorf("install: ui.entry escapes package")
		}
		info, err := os.Stat(entry)
		if err != nil {
			return fmt.Errorf("install: ui.entry %q not found: %w", item.UI.Entry, err)
		}
		if info.IsDir() {
			return fmt.Errorf("install: ui.entry %q is a directory", item.UI.Entry)
		}
	}

	if icon := item.Icon; icon != "" && !strings.HasPrefix(icon, "https://") {
		target := filepath.Join(packageRoot, filepath.FromSlash(icon))
		if !withinPath(packageRoot, target) {
			return fmt.Errorf("install: icon escapes package")
		}
		if info, err := os.Stat(target); err != nil || info.IsDir() {
			return fmt.Errorf("install: icon %q not found", icon)
		}
	}
	return nil
}

// checkCompatibility 校验宿主版本、目标平台与签名钩子。
func (i *Installer) checkCompatibility(item manifest.Manifest, packageRoot string) error {
	if i.hostVersion != "" && !manifest.SatisfiesRange(i.hostVersion, item.Engines.AgentStudio) {
		return fmt.Errorf("%w: requires agentStudio %s, host is %s",
			ErrIncompatible, item.Engines.AgentStudio, i.hostVersion)
	}
	if item.Runtime != nil && item.Runtime.Kind == manifest.RuntimeBinary {
		platform := i.goos + "/" + i.goarch
		found := false
		for _, supported := range item.Platforms {
			if supported == platform {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%w: supports %v, host is %s", ErrIncompatible, item.Platforms, platform)
		}
	}
	if i.verify != nil {
		if err := i.verify(packageRoot, item); err != nil {
			return fmt.Errorf("install: verify package: %w", err)
		}
	}
	return nil
}

func withinPath(root, target string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	relative, err := filepath.Rel(rootAbs, targetAbs)
	if err != nil {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
