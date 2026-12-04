package install

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aicore-labs/ext/manifest"
)

// manifestFile 是扩展包描述文件名。
const manifestFile = "manifest.json"

// LoadManifest 读取扩展包的 manifest.json。
//
// 优先读取根目录；如果压缩包只有一个顶层目录，则在该目录内查找，兼容
// 常见“打包时多一层文件夹”的产物。返回值中的 packageRoot 是 manifest
// 所在目录，后续 ui.entry、process.entry 都相对它解析。
func LoadManifest(directory string) (manifest.Manifest, string, error) {
	if directory == "" {
		return manifest.Manifest{}, "", fmt.Errorf("install: package directory is required")
	}

	root, err := locateManifestRoot(directory)
	if err != nil {
		return manifest.Manifest{}, "", err
	}

	data, err := os.ReadFile(filepath.Join(root, manifestFile))
	if err != nil {
		return manifest.Manifest{}, "", fmt.Errorf("install: read manifest: %w", err)
	}
	item, err := manifest.Parse(data)
	if err != nil {
		return manifest.Manifest{}, "", fmt.Errorf("install: %w", err)
	}
	return item, root, nil
}

func locateManifestRoot(directory string) (string, error) {
	if info, err := os.Stat(filepath.Join(directory, manifestFile)); err == nil && !info.IsDir() {
		return directory, nil
	}

	entries, err := os.ReadDir(directory)
	if err != nil {
		return "", fmt.Errorf("install: read package directory: %w", err)
	}

	directories := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		directories = append(directories, name)
	}
	sort.Strings(directories)
	if len(directories) == 1 {
		candidate := filepath.Join(directory, directories[0])
		if info, err := os.Stat(filepath.Join(candidate, manifestFile)); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("install: %s not found at package root", manifestFile)
}
