package bundle

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type zipEntry struct {
	name    string
	content string
	mode    os.FileMode
}

func writeZip(t *testing.T, entries []zipEntry) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bundle.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	writer := zip.NewWriter(file)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Store}
		if entry.mode != 0 {
			header.SetMode(entry.mode)
		}
		target, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", entry.name, err)
		}
		if _, err := target.Write([]byte(entry.content)); err != nil {
			t.Fatalf("write zip entry %s: %v", entry.name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close zip file: %v", err)
	}
	return path
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestExtractZipWritesNestedFiles(t *testing.T) {
	zipPath := writeZip(t, []zipEntry{
		{name: "manifest.json", content: `{"id":"com.example.x"}`},
		{name: "ui/", mode: os.ModeDir | 0o755},
		{name: "ui/index.html", content: "<html></html>"},
		{name: "server/main.py", content: "print('hi')"},
	})
	dest := t.TempDir()
	if err := ExtractZip(zipPath, dest); err != nil {
		t.Fatalf("extract zip: %v", err)
	}

	if got := readTestFile(t, filepath.Join(dest, "manifest.json")); !strings.Contains(got, "com.example.x") {
		t.Fatalf("manifest content = %q", got)
	}
	if got := readTestFile(t, filepath.Join(dest, "ui", "index.html")); got != "<html></html>" {
		t.Fatalf("index content = %q", got)
	}
	if got := readTestFile(t, filepath.Join(dest, "server", "main.py")); got != "print('hi')" {
		t.Fatalf("main.py content = %q", got)
	}
}

func TestExtractZipRejectsTraversal(t *testing.T) {
	zipPath := writeZip(t, []zipEntry{{name: "../evil.txt", content: "bad"}})
	dest := t.TempDir()
	err := ExtractZip(zipPath, dest)
	if !errors.Is(err, ErrUnsafeEntry) {
		t.Fatalf("want ErrUnsafeEntry, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(dest), "evil.txt")); statErr == nil {
		t.Fatalf("traversal file must not be written")
	}
}

func TestExtractZipRejectsAbsolutePath(t *testing.T) {
	zipPath := writeZip(t, []zipEntry{{name: "/etc/passwd", content: "bad"}})
	if err := ExtractZip(zipPath, t.TempDir()); !errors.Is(err, ErrUnsafeEntry) {
		t.Fatalf("want ErrUnsafeEntry, got %v", err)
	}
}

func TestExtractZipRejectsBackslashPath(t *testing.T) {
	zipPath := writeZip(t, []zipEntry{{name: `ui\index.html`, content: "bad"}})
	if err := ExtractZip(zipPath, t.TempDir()); !errors.Is(err, ErrUnsafeEntry) {
		t.Fatalf("want ErrUnsafeEntry, got %v", err)
	}
}

func TestExtractZipRejectsSymlink(t *testing.T) {
	zipPath := writeZip(t, []zipEntry{{
		name:    "link",
		content: "C:/Windows/System32",
		mode:    os.ModeSymlink | 0o777,
	}})
	if err := ExtractZip(zipPath, t.TempDir()); !errors.Is(err, ErrUnsupportedEntry) {
		t.Fatalf("want ErrUnsupportedEntry, got %v", err)
	}
}

func TestExtractZipEnforcesFileSizeLimit(t *testing.T) {
	zipPath := writeZip(t, []zipEntry{{name: "big.txt", content: strings.Repeat("a", 64)}})
	err := ExtractZipWithLimits(zipPath, t.TempDir(), Limits{MaxFileBytes: 8})
	if !errors.Is(err, ErrEntryTooLarge) {
		t.Fatalf("want ErrEntryTooLarge, got %v", err)
	}
}

func TestExtractZipEnforcesTotalSizeLimit(t *testing.T) {
	zipPath := writeZip(t, []zipEntry{
		{name: "a.txt", content: "12345678"},
		{name: "b.txt", content: "12345678"},
	})
	err := ExtractZipWithLimits(zipPath, t.TempDir(), Limits{MaxTotalBytes: 10})
	if !errors.Is(err, ErrEntryTooLarge) {
		t.Fatalf("want ErrEntryTooLarge, got %v", err)
	}
}

func TestExtractZipEnforcesEntryCount(t *testing.T) {
	zipPath := writeZip(t, []zipEntry{
		{name: "a.txt", content: "1"},
		{name: "b.txt", content: "2"},
	})
	err := ExtractZipWithLimits(zipPath, t.TempDir(), Limits{MaxEntries: 1})
	if !errors.Is(err, ErrTooManyEntries) {
		t.Fatalf("want ErrTooManyEntries, got %v", err)
	}
}

func TestExtractZipRejectsMissingArguments(t *testing.T) {
	if err := ExtractZip("", t.TempDir()); err == nil {
		t.Fatalf("want error for empty zip path")
	}
	if err := ExtractZip(writeZip(t, []zipEntry{{name: "a.txt", content: "1"}}), ""); err == nil {
		t.Fatalf("want error for empty destination")
	}
}

func TestDigestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.bin")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	digest, err := DigestFile(path)
	if err != nil {
		t.Fatalf("digest file: %v", err)
	}
	const want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if digest != want {
		t.Fatalf("digest = %q, want %q", digest, want)
	}
	if _, err := DigestFile(""); err == nil {
		t.Fatalf("want error for empty path")
	}
	if _, err := DigestFile(filepath.Join(t.TempDir(), "missing.bin")); err == nil {
		t.Fatalf("want error for missing file")
	}
}
