package wg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wg-admin/internal/logger"
)

func TestManager_ListBackups(t *testing.T) {
	tmpDir := t.TempDir()
	backupDir := filepath.Join(tmpDir, "backups")
	if err := os.MkdirAll(backupDir, 0750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	manager := NewManagerWithOptions("wg0", tmpDir, filepath.Join(tmpDir, "system"), 20, logger.NewLogger())

	oldPath := filepath.Join(backupDir, "wg0.conf-20250613-100000")
	newPath := filepath.Join(backupDir, "wg0.conf-20250613-120000")
	if err := os.WriteFile(oldPath, []byte("old"), 0600); err != nil {
		t.Fatalf("WriteFile old: %v", err)
	}
	if err := os.WriteFile(newPath, []byte("new"), 0600); err != nil {
		t.Fatalf("WriteFile new: %v", err)
	}
	_ = os.Chtimes(oldPath, time.Date(2025, 6, 13, 10, 0, 0, 0, time.UTC), time.Date(2025, 6, 13, 10, 0, 0, 0, time.UTC))
	_ = os.Chtimes(newPath, time.Date(2025, 6, 13, 12, 0, 0, 0, time.UTC), time.Date(2025, 6, 13, 12, 0, 0, 0, time.UTC))

	backups, err := manager.ListBackups()
	if err != nil {
		t.Fatalf("ListBackups() error = %v", err)
	}
	if len(backups) != 2 {
		t.Fatalf("ListBackups() = %v, want 2 entries", backups)
	}
	if backups[0] != "wg0.conf-20250613-120000" {
		t.Errorf("newest backup = %q, want wg0.conf-20250613-120000", backups[0])
	}
}

func TestManager_ResolveBackupPath(t *testing.T) {
	tmpDir := t.TempDir()
	backupDir := filepath.Join(tmpDir, "backups")
	if err := os.MkdirAll(backupDir, 0750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	manager := NewManagerWithOptions("wg0", tmpDir, filepath.Join(tmpDir, "system"), 20, logger.NewLogger())
	name := "wg0.conf-20250613-120000"
	if err := os.WriteFile(filepath.Join(backupDir, name), []byte("backup"), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	path, err := manager.ResolveBackupPath(name)
	if err != nil {
		t.Fatalf("ResolveBackupPath() error = %v", err)
	}
	if !strings.HasSuffix(path, name) {
		t.Errorf("ResolveBackupPath() = %q, want suffix %q", path, name)
	}

	if _, err := manager.ResolveBackupPath("../wg0.conf-20250613-120000"); err == nil || !strings.Contains(err.Error(), "invalid backup") {
		t.Fatalf("ResolveBackupPath(../...) error = %v, want invalid backup", err)
	}
}
