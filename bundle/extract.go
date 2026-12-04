// Package bundle 负责扩展包的物理布局：zip 安全解包、摘要计算与静态 UI 宿主。
//
// 解包阶段就把路径穿越、符号链接与超大文件挡住，后续流程可以假设目录内
// 文件都是扩展包自身的普通文件。
package bundle

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// 默认解包限制。
const (
	DefaultMaxEntries    = 4096
	DefaultMaxFileBytes  = 32 << 20
	DefaultMaxTotalBytes = 256 << 20
)

var (
	// ErrUnsafeEntry 表示压缩包内存在绝对路径、.. 段或非法字符。
	ErrUnsafeEntry = errors.New("bundle: unsafe zip entry")
	// ErrUnsupportedEntry 表示符号链接、设备文件等不允许的条目。
	ErrUnsupportedEntry = errors.New("bundle: unsupported zip entry")
	// ErrEntryTooLarge 表示单文件或总解压体积超过限制。
	ErrEntryTooLarge = errors.New("bundle: zip content exceeds size limit")
	// ErrTooManyEntries 表示条目数量超过限制。
	ErrTooManyEntries = errors.New("bundle: too many zip entries")
)

// Limits 是解包阶段的安全限额；零值使用默认值。
type Limits struct {
	MaxEntries    int
	MaxFileBytes  int64
	MaxTotalBytes int64
}

func (l Limits) normalized() Limits {
	if l.MaxEntries <= 0 {
		l.MaxEntries = DefaultMaxEntries
	}
	if l.MaxFileBytes <= 0 {
		l.MaxFileBytes = DefaultMaxFileBytes
	}
	if l.MaxTotalBytes <= 0 {
		l.MaxTotalBytes = DefaultMaxTotalBytes
	}
	return l
}

// ExtractZip 使用默认限额解包 zip 到目标目录。
func ExtractZip(zipPath, dest string) error {
	return ExtractZipWithLimits(zipPath, dest, Limits{})
}

// ExtractZipWithLimits 按指定限额解包 zip 到目标目录。
func ExtractZipWithLimits(zipPath, dest string, limits Limits) error {
	if zipPath == "" || dest == "" {
		return fmt.Errorf("bundle: zip path and destination are required")
	}
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip %q: %w", zipPath, err)
	}
	defer func() { _ = reader.Close() }()

	return extractEntries(reader.File, dest, limits)
}

func extractEntries(entries []*zip.File, dest string, limits Limits) error {
	limits = limits.normalized()
	if len(entries) > limits.MaxEntries {
		return fmt.Errorf("%w: %d > %d", ErrTooManyEntries, len(entries), limits.MaxEntries)
	}

	root, err := filepath.Abs(dest)
	if err != nil {
		return fmt.Errorf("resolve destination %q: %w", dest, err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return fmt.Errorf("create destination %q: %w", dest, err)
	}

	var total int64
	for _, entry := range entries {
		if err := extractEntry(root, entry, &total, limits); err != nil {
			return err
		}
	}
	return nil
}

func extractEntry(root string, entry *zip.File, total *int64, limits Limits) error {
	cleaned, err := safeEntryName(entry.Name)
	if err != nil {
		return err
	}

	info := entry.FileInfo()
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: symlink %q", ErrUnsupportedEntry, entry.Name)
	}
	if info.IsDir() {
		return os.MkdirAll(filepath.Join(root, filepath.FromSlash(cleaned)), 0o755)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %q", ErrUnsupportedEntry, entry.Name)
	}

	target := filepath.Join(root, filepath.FromSlash(cleaned))
	if !within(root, target) {
		return fmt.Errorf("%w: %q", ErrUnsafeEntry, entry.Name)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("create directory for %q: %w", entry.Name, err)
	}

	remaining := limits.MaxTotalBytes - *total
	if remaining <= 0 {
		return fmt.Errorf("%w: total limit reached at %q", ErrEntryTooLarge, entry.Name)
	}
	limit := limits.MaxFileBytes
	if remaining < limit {
		limit = remaining
	}

	source, err := entry.Open()
	if err != nil {
		return fmt.Errorf("open zip entry %q: %w", entry.Name, err)
	}
	defer func() { _ = source.Close() }()

	destination, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("create file %q: %w", entry.Name, err)
	}
	written, copyErr := io.Copy(destination, io.LimitReader(source, limit+1))
	closeErr := destination.Close()
	if copyErr != nil {
		return fmt.Errorf("write file %q: %w", entry.Name, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close file %q: %w", entry.Name, closeErr)
	}
	if written > limit {
		_ = os.Remove(target)
		return fmt.Errorf("%w: %q", ErrEntryTooLarge, entry.Name)
	}
	*total += written
	return nil
}

func safeEntryName(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, 0) ||
		strings.Contains(name, `\`) || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("%w: %q", ErrUnsafeEntry, name)
	}
	cleaned := path.Clean(strings.TrimSuffix(name, "/"))
	if cleaned == "." {
		return "", nil
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("%w: %q", ErrUnsafeEntry, name)
	}
	return cleaned, nil
}

func within(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
