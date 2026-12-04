package install

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/aicore-labs/ext/registry"
	"github.com/aicore-labs/ext/signature"
)

// buildSignedZip 生成已签名的扩展包，并返回信任列表。
func buildSignedZip(t *testing.T, publisher string, tamper bool) (string, map[string]string) {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"manifest.json": validManifest,
		"ui/index.html": "<html>panel</html>",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	if err := signature.Sign(root, publisher, "test-key", privateKey); err != nil {
		t.Fatalf("sign: %v", err)
	}

	archive := make(map[string]string, len(files)+1)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		archive[filepath.ToSlash(relative)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("collect files: %v", err)
	}
	if tamper {
		archive["ui/index.html"] = "<html>evil</html>"
	}

	return buildZip(t, archive), map[string]string{
		publisher + "/test-key": base64.StdEncoding.EncodeToString(publicKey),
	}
}

func TestInstallAcceptsSignedPackage(t *testing.T) {
	zipPath, keys := buildSignedZip(t, "acme", false)
	installer, err := New(Options{
		Store:         registry.NewMemory(),
		Root:          filepath.Join(t.TempDir(), "extensions"),
		SignatureKeys: keys,
	})
	if err != nil {
		t.Fatalf("new installer: %v", err)
	}
	if _, err := installer.Install(context.Background(), zipPath); err != nil {
		t.Fatalf("install signed package: %v", err)
	}
}

func TestInstallRejectsTamperedSignedPackage(t *testing.T) {
	zipPath, keys := buildSignedZip(t, "acme", true)
	installer, err := New(Options{
		Store:         registry.NewMemory(),
		Root:          filepath.Join(t.TempDir(), "extensions"),
		SignatureKeys: keys,
	})
	if err != nil {
		t.Fatalf("new installer: %v", err)
	}
	_, err = installer.Install(context.Background(), zipPath)
	if !errors.Is(err, signature.ErrDigest) {
		t.Fatalf("want ErrDigest, got %v", err)
	}
}

func TestInstallRejectsUnsignedPackageWhenKeysConfigured(t *testing.T) {
	zipPath := buildZip(t, map[string]string{
		"manifest.json": validManifest,
		"ui/index.html": "<html>panel</html>",
	})
	installer, err := New(Options{
		Store:         registry.NewMemory(),
		Root:          filepath.Join(t.TempDir(), "extensions"),
		SignatureKeys: map[string]string{"acme": base64.StdEncoding.EncodeToString(make([]byte, ed25519.PublicKeySize))},
	})
	if err != nil {
		t.Fatalf("new installer: %v", err)
	}
	_, err = installer.Install(context.Background(), zipPath)
	if !errors.Is(err, signature.ErrMissing) {
		t.Fatalf("want ErrMissing, got %v", err)
	}
}

func TestInstallRejectsUnknownPublisher(t *testing.T) {
	zipPath, _ := buildSignedZip(t, "acme", false)
	otherPublic, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	installer, err := New(Options{
		Store:         registry.NewMemory(),
		Root:          filepath.Join(t.TempDir(), "extensions"),
		SignatureKeys: map[string]string{"other": base64.StdEncoding.EncodeToString(otherPublic)},
	})
	if err != nil {
		t.Fatalf("new installer: %v", err)
	}
	_, err = installer.Install(context.Background(), zipPath)
	if !errors.Is(err, signature.ErrUntrusted) {
		t.Fatalf("want ErrUntrusted, got %v", err)
	}
}
