package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePackageDir(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatalf("create directory for %s: %v", name, err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return root
}

func TestInspectDirAcceptsValidPackage(t *testing.T) {
	root := writePackageDir(t, map[string]string{
		"manifest.json": validManifest,
		"ui/index.html": "<html>dev</html>",
	})

	item, err := InspectDir(root)
	if err != nil {
		t.Fatalf("inspect dir: %v", err)
	}
	if item.ID != "com.example.hello" || item.UI.Protocol != 1 || item.Permissions.Storage != "host" {
		t.Fatalf("unexpected manifest: %+v", item)
	}
}

func TestInspectDirSupportsSingleTopLevelDirectory(t *testing.T) {
	root := writePackageDir(t, map[string]string{
		"hello/manifest.json": validManifest,
		"hello/ui/index.html": "<html>nested</html>",
	})

	item, err := InspectDir(root)
	if err != nil {
		t.Fatalf("inspect nested dir: %v", err)
	}
	if item.ID != "com.example.hello" {
		t.Fatalf("unexpected id: %q", item.ID)
	}
}

func TestInspectDirRejectsMissingUIEntry(t *testing.T) {
	root := writePackageDir(t, map[string]string{"manifest.json": validManifest})

	_, err := InspectDir(root)
	if err == nil || !strings.Contains(err.Error(), "ui.entry") {
		t.Fatalf("want ui.entry error, got %v", err)
	}
}

func TestInspectDirRejectsUnknownManifestField(t *testing.T) {
	manifestJSON := strings.Replace(validManifest, `"schemaVersion": 1`, `"schemaVersion": 1, "surprise": true`, 1)
	root := writePackageDir(t, map[string]string{
		"manifest.json": manifestJSON,
		"ui/index.html": "<html></html>",
	})

	_, err := InspectDir(root)
	if err == nil || !strings.Contains(err.Error(), `unknown field "surprise"`) {
		t.Fatalf("want unknown field error, got %v", err)
	}
}

func TestInspectDirRejectsDirectoryWithoutManifest(t *testing.T) {
	root := writePackageDir(t, map[string]string{"readme.txt": "nothing here"})

	if _, err := InspectDir(root); err == nil || !strings.Contains(err.Error(), "manifest.json not found") {
		t.Fatalf("want missing manifest error, got %v", err)
	}
	if _, err := InspectDir(""); err == nil {
		t.Fatalf("want error for empty directory argument")
	}
}
