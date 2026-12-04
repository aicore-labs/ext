package registry

import (
	"context"
	"errors"
	"testing"

	"github.com/aicore-labs/ext/manifest"
)

func sampleExtension(id string, order int) Extension {
	return Extension{
		ID:            id,
		Kind:          manifest.KindUI,
		Type:          manifest.UITypeBundled,
		Name:          "示例扩展",
		ActiveVersion: "1.0.0",
		Enabled:       false,
		Source:        SourceZip,
		Manifest:      manifest.Manifest{ID: id, Version: "1.0.0"},
		State:         StateInstalled,
		SortOrder:     order,
		InstalledAt:   "2026-11-29T10:00:00Z",
		UpdatedAt:     "2026-11-29T10:00:00Z",
	}
}

func TestMemorySaveGetListOrdersBySortOrder(t *testing.T) {
	store := NewMemory()
	ctx := context.Background()

	if err := store.Save(ctx, sampleExtension("com.example.b", 20)); err != nil {
		t.Fatalf("save b: %v", err)
	}
	if err := store.Save(ctx, sampleExtension("com.example.a", 10)); err != nil {
		t.Fatalf("save a: %v", err)
	}

	items, err := store.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(items) != 2 || items[0].ID != "com.example.a" || items[1].ID != "com.example.b" {
		t.Fatalf("unexpected order: %+v", items)
	}

	item, err := store.Get(ctx, "com.example.a")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if item.Name != "示例扩展" {
		t.Fatalf("unexpected item: %+v", item)
	}
}

func TestMemoryRejectsInvalidAndMissing(t *testing.T) {
	store := NewMemory()
	ctx := context.Background()

	if err := store.Save(ctx, Extension{State: StateInstalled}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid for empty id, got %v", err)
	}
	if err := store.Save(ctx, Extension{ID: "com.example.x"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid for empty state, got %v", err)
	}
	if _, err := store.Get(ctx, "com.example.missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if _, err := store.Get(ctx, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
	if err := store.Delete(ctx, "com.example.missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound on delete, got %v", err)
	}
}

func TestMemoryDeleteRemovesVersionsAndKV(t *testing.T) {
	store := NewMemory()
	ctx := context.Background()
	if err := store.Save(ctx, sampleExtension("com.example.x", 0)); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := store.SaveVersion(ctx, Version{
		ExtensionID: "com.example.x",
		Version:     "1.0.0",
		Digest:      "digest",
		Status:      "active",
	}); err != nil {
		t.Fatalf("save version: %v", err)
	}
	if err := store.SetKV(ctx, "com.example.x", "k", "v"); err != nil {
		t.Fatalf("set kv: %v", err)
	}

	if err := store.Delete(ctx, "com.example.x"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	versions, err := store.ListVersions(ctx, "com.example.x")
	if err != nil {
		t.Fatalf("list versions: %v", err)
	}
	if len(versions) != 0 {
		t.Fatalf("versions not removed: %+v", versions)
	}
	if _, err := store.GetKV(ctx, "com.example.x", "k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("kv not removed: %v", err)
	}
}

func TestMemoryVersionsUpsert(t *testing.T) {
	store := NewMemory()
	ctx := context.Background()

	for _, status := range []string{"active", "broken"} {
		if err := store.SaveVersion(ctx, Version{
			ExtensionID: "com.example.x",
			Version:     "1.0.0",
			Status:      status,
		}); err != nil {
			t.Fatalf("save version: %v", err)
		}
	}
	versions, err := store.ListVersions(ctx, "com.example.x")
	if err != nil {
		t.Fatalf("list versions: %v", err)
	}
	if len(versions) != 1 || versions[0].Status != "broken" {
		t.Fatalf("version upsert failed: %+v", versions)
	}
	if err := store.SaveVersion(ctx, Version{ExtensionID: "com.example.x"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid for empty version, got %v", err)
	}
}

func TestMemoryKV(t *testing.T) {
	store := NewMemory()
	ctx := context.Background()

	if _, err := store.GetKV(ctx, "com.example.x", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if err := store.SetKV(ctx, "com.example.x", "k", "v1"); err != nil {
		t.Fatalf("set kv: %v", err)
	}
	if err := store.SetKV(ctx, "com.example.x", "k", "v2"); err != nil {
		t.Fatalf("overwrite kv: %v", err)
	}
	all, err := store.ListKV(ctx, "com.example.x")
	if err != nil {
		t.Fatalf("list kv: %v", err)
	}
	if all["k"] != "v2" {
		t.Fatalf("kv value = %q", all["k"])
	}
	if err := store.DeleteKV(ctx, "com.example.x", "k"); err != nil {
		t.Fatalf("delete kv: %v", err)
	}
	if err := store.DeleteKV(ctx, "com.example.x", "k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if err := store.SetKV(ctx, "com.example.x", "", "v"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
}
