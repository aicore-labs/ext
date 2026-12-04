package install

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aicore-labs/ext/manifest"
	"github.com/aicore-labs/ext/registry"
)

const validManifest = `{
  "schemaVersion": 1,
  "kind": "ui",
  "id": "com.example.hello",
  "name": "Hello 扩展",
  "version": "1.0.0",
  "engines": {"agentStudio": ">=0.6.0"},
  "ui": {"type": "bundled", "load": "server", "entry": "ui/index.html", "protocol": 1},
  "permissions": {"storage": "host"}
}`

func buildZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "extension.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	writer := zip.NewWriter(file)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("create entry %s: %v", name, err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatalf("write entry %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}
	return path
}

func newTestInstaller(t *testing.T) (*Installer, *registry.Memory, string, string) {
	t.Helper()
	store := registry.NewMemory()
	root := filepath.Join(t.TempDir(), "extensions")
	dataRoot := filepath.Join(t.TempDir(), "extension-data")
	installer, err := New(Options{Store: store, Root: root, DataRoot: dataRoot})
	if err != nil {
		t.Fatalf("new installer: %v", err)
	}
	return installer, store, root, dataRoot
}

func TestInstallStoresExtensionFilesAndVersion(t *testing.T) {
	installer, store, root, _ := newTestInstaller(t)
	zipPath := buildZip(t, map[string]string{
		"manifest.json": validManifest,
		"ui/index.html": "<html>hello</html>",
	})

	record, err := installer.Install(context.Background(), zipPath)
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if record.State != registry.StateInstalled || record.Enabled {
		t.Fatalf("unexpected record: %+v", record)
	}
	if record.ActiveVersion != "1.0.0" || record.SidebarGroup != "扩展" {
		t.Fatalf("unexpected manifest defaults: %+v", record)
	}

	entry := filepath.Join(root, "com.example.hello", "1.0.0", "ui", "index.html")
	if _, err := os.Stat(entry); err != nil {
		t.Fatalf("installed ui entry missing: %v", err)
	}

	stored, err := store.Get(context.Background(), "com.example.hello")
	if err != nil {
		t.Fatalf("get stored: %v", err)
	}
	if stored.Name != "Hello 扩展" || stored.Manifest.UI.Protocol != 1 {
		t.Fatalf("unexpected stored extension: %+v", stored)
	}

	versions, err := store.ListVersions(context.Background(), "com.example.hello")
	if err != nil {
		t.Fatalf("list versions: %v", err)
	}
	if len(versions) != 1 || len(versions[0].Digest) != 64 {
		t.Fatalf("unexpected versions: %+v", versions)
	}
}

func TestInstallSupportsSingleTopLevelDirectory(t *testing.T) {
	installer, _, root, _ := newTestInstaller(t)
	zipPath := buildZip(t, map[string]string{
		"hello/manifest.json": validManifest,
		"hello/ui/index.html": "<html>nested</html>",
	})

	if _, err := installer.Install(context.Background(), zipPath); err != nil {
		t.Fatalf("install nested package: %v", err)
	}
	entry := filepath.Join(root, "com.example.hello", "1.0.0", "ui", "index.html")
	data, err := os.ReadFile(entry)
	if err != nil {
		t.Fatalf("read nested entry: %v", err)
	}
	if !strings.Contains(string(data), "nested") {
		t.Fatalf("unexpected entry content: %q", string(data))
	}
}

func TestInstallRejectsMissingManifest(t *testing.T) {
	installer, _, _, _ := newTestInstaller(t)
	zipPath := buildZip(t, map[string]string{"ui/index.html": "<html></html>"})
	if _, err := installer.Install(context.Background(), zipPath); err == nil ||
		!strings.Contains(err.Error(), "manifest.json not found") {
		t.Fatalf("want missing manifest error, got %v", err)
	}
}

func TestInstallRejectsMissingUIEntry(t *testing.T) {
	installer, _, _, _ := newTestInstaller(t)
	zipPath := buildZip(t, map[string]string{
		"manifest.json": validManifest,
		"ui/other.html": "<html></html>",
	})
	if _, err := installer.Install(context.Background(), zipPath); err == nil ||
		!strings.Contains(err.Error(), "ui.entry") {
		t.Fatalf("want ui.entry error, got %v", err)
	}
}

func TestInstallRejectsInvalidManifest(t *testing.T) {
	installer, _, _, _ := newTestInstaller(t)
	invalid := strings.Replace(validManifest, `"schemaVersion": 1`, `"schemaVersion": 2`, 1)
	zipPath := buildZip(t, map[string]string{
		"manifest.json": invalid,
		"ui/index.html": "<html></html>",
	})
	if _, err := installer.Install(context.Background(), zipPath); err == nil ||
		!strings.Contains(err.Error(), "schemaVersion") {
		t.Fatalf("want schemaVersion error, got %v", err)
	}
}

func TestInstallRejectsDuplicateVersion(t *testing.T) {
	installer, _, _, _ := newTestInstaller(t)
	zipPath := buildZip(t, map[string]string{
		"manifest.json": validManifest,
		"ui/index.html": "<html></html>",
	})
	if _, err := installer.Install(context.Background(), zipPath); err != nil {
		t.Fatalf("first install: %v", err)
	}
	if _, err := installer.Install(context.Background(), zipPath); !errors.Is(err, ErrVersionExists) {
		t.Fatalf("want ErrVersionExists, got %v", err)
	}
}

func TestInstallRejectsEnabledExtension(t *testing.T) {
	installer, store, _, _ := newTestInstaller(t)
	ctx := context.Background()
	if err := store.Save(ctx, registry.Extension{
		ID:      "com.example.hello",
		State:   registry.StateEnabled,
		Enabled: true,
	}); err != nil {
		t.Fatalf("seed extension: %v", err)
	}
	zipPath := buildZip(t, map[string]string{
		"manifest.json": validManifest,
		"ui/index.html": "<html></html>",
	})
	if _, err := installer.Install(ctx, zipPath); !errors.Is(err, ErrEnabled) {
		t.Fatalf("want ErrEnabled, got %v", err)
	}
}

func TestUninstallRemovesFilesAndRecord(t *testing.T) {
	installer, store, root, _ := newTestInstaller(t)
	ctx := context.Background()
	zipPath := buildZip(t, map[string]string{
		"manifest.json": validManifest,
		"ui/index.html": "<html></html>",
	})
	if _, err := installer.Install(ctx, zipPath); err != nil {
		t.Fatalf("install: %v", err)
	}

	if err := installer.Uninstall(ctx, "com.example.hello", false); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "com.example.hello")); !os.IsNotExist(err) {
		t.Fatalf("extension directory still exists: %v", err)
	}
	if _, err := store.Get(ctx, "com.example.hello"); !errors.Is(err, registry.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if err := installer.Uninstall(ctx, "com.example.hello", false); !errors.Is(err, registry.ErrNotFound) {
		t.Fatalf("want ErrNotFound on second uninstall, got %v", err)
	}
}

func TestUninstallRejectsEnabledExtension(t *testing.T) {
	installer, store, _, _ := newTestInstaller(t)
	ctx := context.Background()
	if err := store.Save(ctx, registry.Extension{
		ID:      "com.example.hello",
		State:   registry.StateRunning,
		Enabled: true,
	}); err != nil {
		t.Fatalf("seed extension: %v", err)
	}
	if err := installer.Uninstall(ctx, "com.example.hello", false); !errors.Is(err, ErrEnabled) {
		t.Fatalf("want ErrEnabled, got %v", err)
	}
}

func TestUninstallPurgesDataWhenRequested(t *testing.T) {
	installer, _, _, dataRoot := newTestInstaller(t)
	ctx := context.Background()
	dataFile := filepath.Join(dataRoot, "com.example.hello", "state.db")
	if err := os.MkdirAll(filepath.Dir(dataFile), 0o755); err != nil {
		t.Fatalf("create data dir: %v", err)
	}
	if err := os.WriteFile(dataFile, []byte("data"), 0o644); err != nil {
		t.Fatalf("write data: %v", err)
	}

	zipPath := buildZip(t, map[string]string{
		"manifest.json": validManifest,
		"ui/index.html": "<html></html>",
	})
	if _, err := installer.Install(ctx, zipPath); err != nil {
		t.Fatalf("install: %v", err)
	}
	if err := installer.Uninstall(ctx, "com.example.hello", false); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if _, err := os.Stat(dataFile); err != nil {
		t.Fatalf("data should be kept: %v", err)
	}

	if _, err := installer.Install(ctx, zipPath); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	if err := installer.Uninstall(ctx, "com.example.hello", true); err != nil {
		t.Fatalf("uninstall with purge: %v", err)
	}
	if _, err := os.Stat(dataFile); !os.IsNotExist(err) {
		t.Fatalf("data should be purged: %v", err)
	}
}

func TestNewRequiresStoreAndRoot(t *testing.T) {
	if _, err := New(Options{Root: t.TempDir()}); err == nil {
		t.Fatalf("want error for nil store")
	}
	if _, err := New(Options{Store: registry.NewMemory()}); err == nil {
		t.Fatalf("want error for empty root")
	}
}

func TestLoadManifestRejectsAmbiguousLayout(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.MkdirAll(filepath.Join(directory, name), 0o755); err != nil {
			t.Fatalf("create dir: %v", err)
		}
	}
	if _, _, err := LoadManifest(directory); err == nil {
		t.Fatalf("want error for ambiguous layout")
	}
	if _, _, err := LoadManifest(""); err == nil {
		t.Fatalf("want error for empty directory")
	}
}

func newInstallerWith(t *testing.T, options Options) (*Installer, *registry.Memory) {
	t.Helper()
	if options.Store == nil {
		options.Store = registry.NewMemory()
	}
	if options.Root == "" {
		options.Root = filepath.Join(t.TempDir(), "extensions")
	}
	installer, err := New(options)
	if err != nil {
		t.Fatalf("new installer: %v", err)
	}
	store, ok := options.Store.(*registry.Memory)
	if !ok {
		t.Fatalf("unexpected store type")
	}
	return installer, store
}

func TestInstallRejectsIncompatibleHostVersion(t *testing.T) {
	manifestJSON := strings.Replace(validManifest, `">=0.6.0"`, `">=9.0.0"`, 1)
	zipPath := buildZip(t, map[string]string{
		"manifest.json": manifestJSON,
		"ui/index.html": "<html></html>",
	})
	installer, _ := newInstallerWith(t, Options{HostVersion: "0.6.0"})
	if _, err := installer.Install(context.Background(), zipPath); !errors.Is(err, ErrIncompatible) {
		t.Fatalf("want ErrIncompatible, got %v", err)
	}
}

func TestInstallAcceptsCompatibleHostVersion(t *testing.T) {
	zipPath := buildZip(t, map[string]string{
		"manifest.json": validManifest,
		"ui/index.html": "<html></html>",
	})
	installer, _ := newInstallerWith(t, Options{HostVersion: "0.6.0"})
	if _, err := installer.Install(context.Background(), zipPath); err != nil {
		t.Fatalf("install: %v", err)
	}
}

const binaryManifest = `{
  "schemaVersion": 1,
  "kind": "ui",
  "id": "com.example.bin",
  "name": "Binary 扩展",
  "version": "1.0.0",
  "engines": {"agentStudio": ">=0.6.0"},
  "platforms": ["windows/amd64"],
  "runtime": {"kind": "binary"},
  "ui": {"type": "bundled", "load": "inline", "entry": "index.html", "protocol": 1},
  "process": {"mode": "worker", "entry": "bin/${os}-${arch}/app${exe}"},
  "permissions": {"storage": "host"}
}`

func TestInstallRejectsIncompatiblePlatform(t *testing.T) {
	zipPath := buildZip(t, map[string]string{
		"manifest.json": binaryManifest,
		"index.html":    "<html></html>",
	})
	installer, _ := newInstallerWith(t, Options{GOOS: "linux", GOARCH: "amd64"})
	if _, err := installer.Install(context.Background(), zipPath); !errors.Is(err, ErrIncompatible) {
		t.Fatalf("want ErrIncompatible, got %v", err)
	}

	matching, _ := newInstallerWith(t, Options{GOOS: "windows", GOARCH: "amd64"})
	if _, err := matching.Install(context.Background(), zipPath); err != nil {
		t.Fatalf("matching platform should install: %v", err)
	}
}

func TestInstallRunsVerifier(t *testing.T) {
	zipPath := buildZip(t, map[string]string{
		"manifest.json": validManifest,
		"ui/index.html": "<html></html>",
	})
	installer, _ := newInstallerWith(t, Options{
		Verify: func(string, manifest.Manifest) error { return errors.New("unsigned package") },
	})
	if _, err := installer.Install(context.Background(), zipPath); err == nil ||
		!strings.Contains(err.Error(), "unsigned package") {
		t.Fatalf("want verifier error, got %v", err)
	}
}
