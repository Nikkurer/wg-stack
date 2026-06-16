package fsutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureDir_existingWritable(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureDir(dir, 0750); err != nil {
		t.Fatalf("EnsureDir() error = %v", err)
	}
}

func TestEnsureDir_createsMissing(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "nested", "dir")
	if err := EnsureDir(dir, 0750); err != nil {
		t.Fatalf("EnsureDir() error = %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
}

func TestEnsureDir_readOnlyParent(t *testing.T) {
	base := t.TempDir()
	ro := filepath.Join(base, "readonly")
	if err := os.Mkdir(ro, 0500); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}

	target := filepath.Join(ro, "child")
	err := EnsureDir(target, 0750)
	if err == nil {
		t.Fatal("EnsureDir() expected error")
	}
	if !strings.Contains(err.Error(), "insufficient permissions") {
		t.Fatalf("EnsureDir() error = %v, want permission error", err)
	}
}

func TestCheckParentDirWritable(t *testing.T) {
	base := t.TempDir()
	socketPath := filepath.Join(base, "wg-admin.sock")
	if err := CheckParentDirWritable(socketPath); err != nil {
		t.Fatalf("CheckParentDirWritable() error = %v", err)
	}
}

func TestCheckParentDirWritable_readOnly(t *testing.T) {
	base := t.TempDir()
	ro := filepath.Join(base, "readonly")
	if err := os.Mkdir(ro, 0500); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}

	socketPath := filepath.Join(ro, "wg-admin.sock")
	err := CheckParentDirWritable(socketPath)
	if err == nil {
		t.Fatal("CheckParentDirWritable() expected error")
	}
	if !strings.Contains(err.Error(), "insufficient permissions") {
		t.Fatalf("CheckParentDirWritable() error = %v, want permission error", err)
	}
}
