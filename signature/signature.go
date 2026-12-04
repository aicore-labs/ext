// Package signature 校验扩展包发布者签名。
//
// 签名对象是包内文件的目录树摘要（sha256），不依赖 zip 压缩细节：
//   - 对每个文件计算 sha256，按相对路径排序后写入摘要流；
//   - signature.json 自身不参与摘要；
//   - 签名算法为 Ed25519，公钥由宿主通过信任列表提供。
package signature

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FileName 是签名文件在扩展包根目录下的固定文件名。
const FileName = "signature.json"

// AlgorithmEd25519 是当前唯一支持的签名算法。
const AlgorithmEd25519 = "ed25519"

var (
	// ErrMissing 表示扩展包没有签名文件。
	ErrMissing = errors.New("signature: signature.json is missing")
	// ErrInvalid 表示签名文件格式或包内文件不受支持。
	ErrInvalid = errors.New("signature: invalid signature file")
	// ErrUntrusted 表示签名发布者不在信任列表中，或公钥非法。
	ErrUntrusted = errors.New("signature: publisher is not trusted")
	// ErrDigest 表示包内容摘要与签名声明不一致。
	ErrDigest = errors.New("signature: package digest mismatch")
)

// Envelope 是 signature.json 的结构。
type Envelope struct {
	Schema    int    `json:"schema"`
	Publisher string `json:"publisher"`
	KeyID     string `json:"keyId,omitempty"`
	Algorithm string `json:"algorithm"`
	Digest    string `json:"digest"`
	Signature string `json:"signature"`
}

// Load 读取并解析扩展包根目录下的 signature.json。
func Load(root string) (Envelope, error) {
	data, err := os.ReadFile(filepath.Join(root, FileName))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Envelope{}, ErrMissing
		}
		return Envelope{}, fmt.Errorf("signature: read signature file: %w", err)
	}
	var envelope Envelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return Envelope{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if envelope.Schema != 1 {
		return Envelope{}, fmt.Errorf("%w: schema must be 1", ErrInvalid)
	}
	if strings.TrimSpace(envelope.Publisher) == "" {
		return Envelope{}, fmt.Errorf("%w: publisher is required", ErrInvalid)
	}
	if envelope.Algorithm != AlgorithmEd25519 {
		return Envelope{}, fmt.Errorf("%w: unsupported algorithm %q", ErrInvalid, envelope.Algorithm)
	}
	if !strings.HasPrefix(envelope.Digest, "sha256:") {
		return Envelope{}, fmt.Errorf("%w: digest must be sha256:<hex>", ErrInvalid)
	}
	if _, err := base64.StdEncoding.DecodeString(envelope.Signature); err != nil {
		return Envelope{}, fmt.Errorf("%w: signature is not base64", ErrInvalid)
	}
	return envelope, nil
}

// Verify 校验包签名；keys 为空表示未配置信任根，直接跳过。
//
// keys 的键优先匹配 "<publisher>/<keyId>"，其次匹配 "<publisher>"。
func Verify(root string, keys map[string]string) error {
	if len(keys) == 0 {
		return nil
	}
	envelope, err := Load(root)
	if err != nil {
		return err
	}
	encoded, ok := lookupKey(keys, envelope)
	if !ok {
		return fmt.Errorf("%w: %s", ErrUntrusted, envelope.Publisher)
	}
	publicKey, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: invalid public key for %s", ErrUntrusted, envelope.Publisher)
	}
	signature, err := base64.StdEncoding.DecodeString(envelope.Signature)
	if err != nil {
		return fmt.Errorf("%w: signature is not base64", ErrInvalid)
	}
	if !ed25519.Verify(ed25519.PublicKey(publicKey), []byte(envelope.Digest), signature) {
		return fmt.Errorf("%w: %s", ErrInvalid, envelope.Publisher)
	}
	digest, err := TreeDigest(root)
	if err != nil {
		return err
	}
	if !strings.EqualFold(digest, envelope.Digest) {
		return fmt.Errorf("%w: %s", ErrDigest, envelope.Publisher)
	}
	return nil
}

// Sign 为目录生成 signature.json；私钥由发布方保管，宿主只保存公钥。
func Sign(root, publisher, keyID string, privateKey ed25519.PrivateKey) error {
	if len(privateKey) != ed25519.PrivateKeySize {
		return fmt.Errorf("signature: invalid private key")
	}
	if strings.TrimSpace(publisher) == "" {
		return fmt.Errorf("%w: publisher is required", ErrInvalid)
	}
	digest, err := TreeDigest(root)
	if err != nil {
		return err
	}
	envelope := Envelope{
		Schema:    1,
		Publisher: publisher,
		KeyID:     keyID,
		Algorithm: AlgorithmEd25519,
		Digest:    digest,
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, []byte(digest))),
	}
	data, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return fmt.Errorf("signature: encode signature file: %w", err)
	}
	if err := os.WriteFile(filepath.Join(root, FileName), data, 0o644); err != nil {
		return fmt.Errorf("signature: write signature file: %w", err)
	}
	return nil
}

// TreeDigest 计算目录树的 sha256 摘要，格式为 "sha256:<hex>"。
func TreeDigest(root string) (string, error) {
	files := make([]string, 0, 16)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink %s", ErrInvalid, filepath.ToSlash(relative))
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%w: unsupported file %s", ErrInvalid, filepath.ToSlash(relative))
		}
		if filepath.ToSlash(relative) == FileName {
			return nil
		}
		files = append(files, relative)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("signature: walk package: %w", err)
	}
	sort.Slice(files, func(a, b int) bool {
		return filepath.ToSlash(files[a]) < filepath.ToSlash(files[b])
	})

	hasher := sha256.New()
	for _, relative := range files {
		data, err := os.ReadFile(filepath.Join(root, relative))
		if err != nil {
			return "", fmt.Errorf("signature: read %s: %w", relative, err)
		}
		sum := sha256.Sum256(data)
		_, _ = fmt.Fprintf(hasher, "%s  %s\n", hex.EncodeToString(sum[:]), filepath.ToSlash(relative))
	}
	return "sha256:" + hex.EncodeToString(hasher.Sum(nil)), nil
}

func lookupKey(keys map[string]string, envelope Envelope) (string, bool) {
	if envelope.KeyID != "" {
		if value, ok := keys[envelope.Publisher+"/"+envelope.KeyID]; ok {
			return value, true
		}
	}
	value, ok := keys[envelope.Publisher]
	return value, ok
}
