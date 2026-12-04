package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

// DigestFile 计算文件的 SHA-256 摘要（小写十六进制）。
func DigestFile(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("bundle: digest path is required")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open %q: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("read %q: %w", path, err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
