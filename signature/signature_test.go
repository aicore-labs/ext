package signature

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newSignedPackage(t *testing.T, publisher, keyID string) (string, ed25519.PrivateKey, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte(`{"id":"com.example.x"}`), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "ui"), 0o755); err != nil {
		t.Fatalf("mkdir ui: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "ui", "index.html"), []byte("<html></html>"), 0o644); err != nil {
		t.Fatalf("write ui: %v", err)
	}
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	if err := Sign(root, publisher, keyID, privateKey); err != nil {
		t.Fatalf("sign: %v", err)
	}
	return root, privateKey, base64.StdEncoding.EncodeToString(publicKey)
}

func TestSignAndVerify(t *testing.T) {
	root, _, encoded := newSignedPackage(t, "acme", "")
	if err := Verify(root, map[string]string{"acme": encoded}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

func TestVerifyUsesPublisherKeyIDPair(t *testing.T) {
	root, _, encoded := newSignedPackage(t, "acme", "k1")
	keys := map[string]string{"acme/k1": encoded, "acme": "invalid-base64"}
	if err := Verify(root, keys); err != nil {
		t.Fatalf("verify with keyId: %v", err)
	}
}

func TestVerifySkippedWithoutKeys(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := Verify(root, nil); err != nil {
		t.Fatalf("verify without keys should skip: %v", err)
	}
}

func TestTreeDigestIgnoresSignatureFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	before, err := TreeDigest(root)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	if err := Sign(root, "acme", "", privateKey); err != nil {
		t.Fatalf("sign: %v", err)
	}
	after, err := TreeDigest(root)
	if err != nil {
		t.Fatalf("digest after sign: %v", err)
	}
	if before != after {
		t.Fatalf("signature file changed digest: %s != %s", before, after)
	}
}

func TestVerifyRejectsTampering(t *testing.T) {
	root, _, encoded := newSignedPackage(t, "acme", "")
	if err := os.WriteFile(filepath.Join(root, "ui", "index.html"), []byte("<html>evil</html>"), 0o644); err != nil {
		t.Fatalf("tamper: %v", err)
	}
	if err := Verify(root, map[string]string{"acme": encoded}); !errors.Is(err, ErrDigest) {
		t.Fatalf("want ErrDigest, got %v", err)
	}
}

func TestVerifyRejectsUntrustedPublisher(t *testing.T) {
	root, _, encoded := newSignedPackage(t, "acme", "")
	if err := Verify(root, map[string]string{"other": encoded}); !errors.Is(err, ErrUntrusted) {
		t.Fatalf("want ErrUntrusted, got %v", err)
	}
}

func TestVerifyRejectsInvalidPublicKey(t *testing.T) {
	root, _, _ := newSignedPackage(t, "acme", "")
	if err := Verify(root, map[string]string{"acme": "not-base64"}); !errors.Is(err, ErrUntrusted) {
		t.Fatalf("want ErrUntrusted, got %v", err)
	}
}

func TestVerifyRejectsMissingSignature(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	keys := map[string]string{"acme": base64.StdEncoding.EncodeToString(make([]byte, ed25519.PublicKeySize))}
	if err := Verify(root, keys); !errors.Is(err, ErrMissing) {
		t.Fatalf("want ErrMissing, got %v", err)
	}
}

func TestLoadRejectsMalformedSignatureFiles(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr error
	}{
		{
			name:    "bad json",
			content: "{not json}",
			wantErr: ErrInvalid,
		},
		{
			name:    "schema mismatch",
			content: `{"schema":2,"publisher":"acme","algorithm":"ed25519","digest":"sha256:00","signature":""}`,
			wantErr: ErrInvalid,
		},
		{
			name:    "missing publisher",
			content: `{"schema":1,"algorithm":"ed25519","digest":"sha256:00","signature":""}`,
			wantErr: ErrInvalid,
		},
		{
			name:    "algorithm unsupported",
			content: `{"schema":1,"publisher":"acme","algorithm":"rsa","digest":"sha256:00","signature":""}`,
			wantErr: ErrInvalid,
		},
		{
			name:    "digest format",
			content: `{"schema":1,"publisher":"acme","algorithm":"ed25519","digest":"md5:00","signature":""}`,
			wantErr: ErrInvalid,
		},
		{
			name:    "signature not base64",
			content: `{"schema":1,"publisher":"acme","algorithm":"ed25519","digest":"sha256:00","signature":"@@@"}`,
			wantErr: ErrInvalid,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, FileName), []byte(testCase.content), 0o644); err != nil {
				t.Fatalf("write signature: %v", err)
			}
			if _, err := Load(root); !errors.Is(err, testCase.wantErr) {
				t.Fatalf("want %v, got %v", testCase.wantErr, err)
			}
		})
	}
}

func TestVerifyRejectsForgedSignature(t *testing.T) {
	root, _, encoded := newSignedPackage(t, "acme", "")
	original, err := os.ReadFile(filepath.Join(root, FileName))
	if err != nil {
		t.Fatalf("read signature: %v", err)
	}
	forged := []byte(`{"schema":1,"publisher":"acme","algorithm":"ed25519","digest":"sha256:00","signature":"` +
		base64.StdEncoding.EncodeToString([]byte("bogus")) + `"}`)
	if err := os.WriteFile(filepath.Join(root, FileName), forged, 0o644); err != nil {
		t.Fatalf("write forged: %v", err)
	}
	if err := Verify(root, map[string]string{"acme": encoded}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, FileName), original, 0o644); err != nil {
		t.Fatalf("restore signature: %v", err)
	}
}

func TestSignRejectsShortPrivateKey(t *testing.T) {
	if err := Sign(t.TempDir(), "acme", "", []byte("short")); err == nil {
		t.Fatalf("want error for short private key")
	}
}

func TestTreeDigestRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "real.txt")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if _, err := TreeDigest(root); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
}
