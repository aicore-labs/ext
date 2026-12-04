// Package registry 定义扩展的领域模型与存储接口。
//
// 生产实现由 biz 适配 storage/extensiondb；本包内置的内存实现用于测试与
// 无数据库场景，避免上层为了可测性引入抽象工厂。
package registry

import (
	"context"
	"errors"

	"github.com/aicore-labs/ext/manifest"
)

var (
	// ErrNotFound 表示扩展不存在。
	ErrNotFound = errors.New("extension: not found")
	// ErrInvalid 表示参数不合法。
	ErrInvalid = errors.New("extension: invalid argument")
)

// 扩展来源。
const (
	SourceZip    = "zip"
	SourceDev    = "dev"
	SourceRemote = "remote"
)

// 扩展状态。
const (
	StateInstalled = "installed"
	StateEnabled   = "enabled"
	StateStarting  = "starting"
	StateRunning   = "running"
	StateStopping  = "stopping"
	StateError     = "error"
	StateDisabled  = "disabled"
)

// Extension 是一个已安装扩展的完整状态。
type Extension struct {
	ID            string
	Kind          string
	Type          string
	Name          string
	ActiveVersion string
	Enabled       bool
	Source        string
	DevPath       string
	Manifest      manifest.Manifest
	State         string
	LastError     string
	SidebarGroup  string
	SortOrder     int
	DefaultMode   string
	LastMode      string
	Background    bool
	InstalledAt   string
	UpdatedAt     string
}

// Version 是一个已安装的扩展版本。
type Version struct {
	ExtensionID  string
	Version      string
	Digest       string
	ManifestJSON string
	Status       string
	InstalledAt  string
}

// Store 是扩展清单的持久化接口。
type Store interface {
	// List 返回全部扩展，按排序值升序。
	List(ctx context.Context) ([]Extension, error)
	// Get 读取一个扩展；不存在时返回 ErrNotFound。
	Get(ctx context.Context, id string) (*Extension, error)
	// Save 新增或整行更新一个扩展。
	Save(ctx context.Context, item Extension) error
	// Delete 删除扩展及其版本。
	Delete(ctx context.Context, id string) error
	// SaveVersion 新增或更新一个版本记录。
	SaveVersion(ctx context.Context, item Version) error
	// ListVersions 返回某个扩展的全部版本。
	ListVersions(ctx context.Context, extensionID string) ([]Version, error)
}

// KVStore 是扩展轻量键值存储的接口（permissions.storage=host）。
type KVStore interface {
	GetKV(ctx context.Context, extensionID, key string) (string, error)
	SetKV(ctx context.Context, extensionID, key, value string) error
	DeleteKV(ctx context.Context, extensionID, key string) error
	ListKV(ctx context.Context, extensionID string) (map[string]string, error)
}

// WindowState 是扩展独立窗口的位置与尺寸。
//
// X/Y/Width/Height 为 nil 表示未记录，由宿主使用 manifest 默认值。
type WindowState struct {
	ExtensionID string
	X           *int
	Y           *int
	Width       *int
	Height      *int
	Maximized   bool
	UpdatedAt   string
}

// WindowStore 是窗口状态的可选持久化接口（extension_window_state）。
type WindowStore interface {
	// GetWindowState 读取窗口状态；不存在时返回 ErrNotFound。
	GetWindowState(ctx context.Context, extensionID string) (*WindowState, error)
	// SaveWindowState 新增或更新窗口状态。
	SaveWindowState(ctx context.Context, item WindowState) error
	// DeleteWindowState 删除窗口状态；不存在时不报错。
	DeleteWindowState(ctx context.Context, extensionID string) error
}
