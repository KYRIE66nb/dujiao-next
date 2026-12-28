package localstore

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"

	"github.com/dujiao-next/internal/modules/upload/contract"
)

func TestStoreSavesFileUnderConfiguredRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uploads")
	store := New(root)
	url, discard, err := store.Save(contract.StoreInput{
		Source:   bytes.NewBufferString("asset-content"),
		Scene:    "common",
		Year:     "2026",
		Month:    "07",
		Filename: "asset.txt",
	})
	if err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if url != "/uploads/common/2026/07/asset.txt" {
		t.Fatalf("public URL got %q", url)
	}
	data, err := os.ReadFile(filepath.Join(root, "common", "2026", "07", "asset.txt"))
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if string(data) != "asset-content" {
		t.Fatalf("saved content got %q", data)
	}
	if err := discard(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "common", "2026", "07", "asset.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("discard should remove the saved file: %v", err)
	}
}

func TestFailedCopyRemovesPartialFile(t *testing.T) {
	root := t.TempDir()
	_, _, err := New(root).Save(contract.StoreInput{
		Source:   io.MultiReader(bytes.NewBufferString("partial"), iotest.ErrReader(io.ErrUnexpectedEOF)),
		Filename: "partial.png",
	})
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected copy error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "partial.png")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial file remains: %v", err)
	}
}
