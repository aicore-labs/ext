package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/aicore-labs/ext/registry"
)

// InstallLink 登记一个本地开发目录（不复制文件）。
//
// DevPath 保存 manifest 所在目录；卸载时不会删除该目录，便于开发者继续
// 修改源码。重复登记同一 ID 会覆盖旧记录（启用中仍拒绝）。
func (i *Installer) InstallLink(ctx context.Context, directory string) (registry.Extension, error) {
	if directory == "" {
		return registry.Extension{}, fmt.Errorf("install: directory is required")
	}
	abs, err := filepath.Abs(directory)
	if err != nil {
		return registry.Extension{}, fmt.Errorf("install: resolve directory: %w", err)
	}
	item, packageRoot, err := LoadManifest(abs)
	if err != nil {
		return registry.Extension{}, err
	}
	if err := validatePackageFiles(item, packageRoot); err != nil {
		return registry.Extension{}, err
	}
	if err := i.checkCompatibility(item, packageRoot); err != nil {
		return registry.Extension{}, err
	}

	i.mu.Lock()
	defer i.mu.Unlock()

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

	manifestJSON, err := json.Marshal(item)
	if err != nil {
		return registry.Extension{}, fmt.Errorf("install: encode manifest: %w", err)
	}
	timestamp := i.timestamp()
	record := i.newExtension(item, timestamp)
	record.Source = registry.SourceDev
	record.DevPath = packageRoot

	if err := i.store.SaveVersion(ctx, registry.Version{
		ExtensionID:  item.ID,
		Version:      item.Version,
		Digest:       "",
		ManifestJSON: string(manifestJSON),
		Status:       "dev",
		InstalledAt:  timestamp,
	}); err != nil {
		return registry.Extension{}, err
	}
	if err := i.store.Save(ctx, record); err != nil {
		return registry.Extension{}, err
	}
	return record, nil
}

// RefreshLink 重新读取开发目录的 manifest，并把清单快照写回数据库。
//
// 开发目录是活代码：新增 process.bridge.methods、权限、设置或工具后必须重新
// 读盘，否则宿主仍按登记时的旧快照校验，只能卸载重装。非开发扩展原样返回。
func (i *Installer) RefreshLink(ctx context.Context, id string) (registry.Extension, error) {
	if id == "" {
		return registry.Extension{}, fmt.Errorf("install: extension id is required")
	}

	i.mu.Lock()
	defer i.mu.Unlock()

	existing, err := i.store.Get(ctx, id)
	if err != nil {
		return registry.Extension{}, err
	}
	if existing.Source != registry.SourceDev || existing.DevPath == "" {
		return *existing, nil
	}

	item, packageRoot, err := LoadManifest(existing.DevPath)
	if err != nil {
		return registry.Extension{}, err
	}
	if item.ID != existing.ID {
		return registry.Extension{}, fmt.Errorf(
			"install: dev manifest declares id %q, expected %q", item.ID, existing.ID)
	}
	if err := validatePackageFiles(item, packageRoot); err != nil {
		return registry.Extension{}, err
	}
	if err := i.checkCompatibility(item, packageRoot); err != nil {
		return registry.Extension{}, err
	}

	manifestJSON, err := json.Marshal(item)
	if err != nil {
		return registry.Extension{}, fmt.Errorf("install: encode manifest: %w", err)
	}
	timestamp := i.timestamp()
	if err := i.store.SaveVersion(ctx, registry.Version{
		ExtensionID:  existing.ID,
		Version:      item.Version,
		ManifestJSON: string(manifestJSON),
		Status:       "dev",
		InstalledAt:  timestamp,
	}); err != nil {
		return registry.Extension{}, err
	}

	record := *existing
	record.Kind = item.Kind
	record.Type = item.UI.Type
	record.Name = item.Name
	record.ActiveVersion = item.Version
	record.Manifest = item
	record.SidebarGroup = sidebarGroup(item)
	record.SortOrder = sidebarSort(item)
	record.DefaultMode = item.UI.DefaultMode
	record.Background = item.Process != nil && item.Process.Background
	record.UpdatedAt = timestamp
	if err := i.store.Save(ctx, record); err != nil {
		return registry.Extension{}, err
	}
	return record, nil
}
