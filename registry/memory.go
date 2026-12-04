package registry

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// Memory 是进程内实现，适合测试与无数据库场景。
type Memory struct {
	mu       sync.RWMutex
	items    map[string]Extension
	versions map[string][]Version
	kv       map[string]map[string]string
	windows  map[string]WindowState
}

// NewMemory 创建一个空的内存存储。
func NewMemory() *Memory {
	return &Memory{
		items:    make(map[string]Extension),
		versions: make(map[string][]Version),
		kv:       make(map[string]map[string]string),
		windows:  make(map[string]WindowState),
	}
}

// List 返回按排序值与 ID 排序的扩展副本。
func (m *Memory) List(_ context.Context) ([]Extension, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	items := make([]Extension, 0, len(m.items))
	for _, item := range m.items {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].SortOrder != items[j].SortOrder {
			return items[i].SortOrder < items[j].SortOrder
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

// Get 读取一个扩展。
func (m *Memory) Get(_ context.Context, id string) (*Extension, error) {
	if id == "" {
		return nil, fmt.Errorf("get extension: %w", ErrInvalid)
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	item, ok := m.items[id]
	if !ok {
		return nil, fmt.Errorf("get extension %q: %w", id, ErrNotFound)
	}
	return &item, nil
}

// Save 新增或整行更新扩展。
func (m *Memory) Save(_ context.Context, item Extension) error {
	if item.ID == "" || item.State == "" {
		return fmt.Errorf("save extension: %w", ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[item.ID] = item
	return nil
}

// Delete 删除扩展及其版本与 KV。
func (m *Memory) Delete(_ context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("delete extension: %w", ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.items[id]; !ok {
		return fmt.Errorf("delete extension %q: %w", id, ErrNotFound)
	}
	delete(m.items, id)
	delete(m.versions, id)
	delete(m.kv, id)
	delete(m.windows, id)
	return nil
}

// SaveVersion 新增或更新版本记录。
func (m *Memory) SaveVersion(_ context.Context, item Version) error {
	if item.ExtensionID == "" || item.Version == "" {
		return fmt.Errorf("save version: %w", ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	versions := m.versions[item.ExtensionID]
	for index := range versions {
		if versions[index].Version == item.Version {
			versions[index] = item
			m.versions[item.ExtensionID] = versions
			return nil
		}
	}
	m.versions[item.ExtensionID] = append(versions, item)
	return nil
}

// ListVersions 返回某个扩展的全部版本。
func (m *Memory) ListVersions(_ context.Context, extensionID string) ([]Version, error) {
	if extensionID == "" {
		return nil, fmt.Errorf("list versions: %w", ErrInvalid)
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	versions := m.versions[extensionID]
	items := make([]Version, len(versions))
	copy(items, versions)
	return items, nil
}

// GetKV 读取一个 KV 值。
func (m *Memory) GetKV(_ context.Context, extensionID, key string) (string, error) {
	if extensionID == "" || key == "" {
		return "", fmt.Errorf("get kv: %w", ErrInvalid)
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	values, ok := m.kv[extensionID]
	if !ok {
		return "", fmt.Errorf("get kv %s/%s: %w", extensionID, key, ErrNotFound)
	}
	value, ok := values[key]
	if !ok {
		return "", fmt.Errorf("get kv %s/%s: %w", extensionID, key, ErrNotFound)
	}
	return value, nil
}

// SetKV 写入一个 KV 值。
func (m *Memory) SetKV(_ context.Context, extensionID, key, value string) error {
	if extensionID == "" || key == "" {
		return fmt.Errorf("set kv: %w", ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	values, ok := m.kv[extensionID]
	if !ok {
		values = make(map[string]string)
		m.kv[extensionID] = values
	}
	values[key] = value
	return nil
}

// DeleteKV 删除一个 KV 值。
func (m *Memory) DeleteKV(_ context.Context, extensionID, key string) error {
	if extensionID == "" || key == "" {
		return fmt.Errorf("delete kv: %w", ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	values, ok := m.kv[extensionID]
	if !ok {
		return fmt.Errorf("delete kv %s/%s: %w", extensionID, key, ErrNotFound)
	}
	if _, ok := values[key]; !ok {
		return fmt.Errorf("delete kv %s/%s: %w", extensionID, key, ErrNotFound)
	}
	delete(values, key)
	return nil
}

// ListKV 返回扩展全部 KV 的副本。
func (m *Memory) ListKV(_ context.Context, extensionID string) (map[string]string, error) {
	if extensionID == "" {
		return nil, fmt.Errorf("list kv: %w", ErrInvalid)
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	values := m.kv[extensionID]
	items := make(map[string]string, len(values))
	for key, value := range values {
		items[key] = value
	}
	return items, nil
}

// GetWindowState 读取窗口状态。
func (m *Memory) GetWindowState(_ context.Context, extensionID string) (*WindowState, error) {
	if extensionID == "" {
		return nil, fmt.Errorf("get window state: %w", ErrInvalid)
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	state, ok := m.windows[extensionID]
	if !ok {
		return nil, fmt.Errorf("get window state %q: %w", extensionID, ErrNotFound)
	}
	return &state, nil
}

// SaveWindowState 新增或更新窗口状态。
func (m *Memory) SaveWindowState(_ context.Context, item WindowState) error {
	if item.ExtensionID == "" {
		return fmt.Errorf("save window state: %w", ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.windows[item.ExtensionID] = item
	return nil
}

// DeleteWindowState 删除窗口状态；不存在时不报错。
func (m *Memory) DeleteWindowState(_ context.Context, extensionID string) error {
	if extensionID == "" {
		return fmt.Errorf("delete window state: %w", ErrInvalid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.windows, extensionID)
	return nil
}
