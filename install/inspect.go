package install

import (
	"fmt"
	"os"

	"github.com/aicore-labs/ext/bundle"
	"github.com/aicore-labs/ext/manifest"
)

// Inspect 解包并校验一个扩展包，返回 manifest 但不落库。
//
// 用于更新前确认目标扩展与版本；临时目录会在返回前清理。
func Inspect(zipPath string) (manifest.Manifest, error) {
	if zipPath == "" {
		return manifest.Manifest{}, fmt.Errorf("install: zip path is required")
	}
	staging, err := os.MkdirTemp("", "agentstudio-ext-inspect-")
	if err != nil {
		return manifest.Manifest{}, fmt.Errorf("install: create staging: %w", err)
	}
	defer func() { _ = os.RemoveAll(staging) }()

	if err := bundle.ExtractZip(zipPath, staging); err != nil {
		return manifest.Manifest{}, err
	}
	return InspectDir(staging)
}

// InspectDir 校验一个已解包的扩展包目录，返回 manifest 但不落库。
//
// manifest 必须位于目录根或唯一的顶层目录（与 LoadManifest 语义一致）。
// 文件布局校验与 Inspect 共用同一实现，开发目录与 zip 的规则不会漂移。
func InspectDir(directory string) (manifest.Manifest, error) {
	if directory == "" {
		return manifest.Manifest{}, fmt.Errorf("install: package directory is required")
	}
	item, packageRoot, err := LoadManifest(directory)
	if err != nil {
		return manifest.Manifest{}, err
	}
	if err := validatePackageFiles(item, packageRoot); err != nil {
		return manifest.Manifest{}, err
	}
	return item, nil
}
