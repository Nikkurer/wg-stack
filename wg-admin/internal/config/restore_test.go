package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
	"wg-admin/internal/wg"
)

type backupWGManager struct {
	mockWGManager
	real *wg.Manager
}

func (m *backupWGManager) ListBackups() ([]string, error) {
	return m.real.ListBackups()
}

func (m *backupWGManager) ResolveBackupPath(name string) (string, error) {
	return m.real.ResolveBackupPath(name)
}

func (m *backupWGManager) CreateBackup() (string, error) {
	return m.real.CreateBackup()
}

func newBackupTestManager(t *testing.T, tmpDir string, peerStorage *storage.PeerStorage, log *logger.Logger) (*Manager, *backupWGManager) {
	t.Helper()
	systemDir := filepath.Join(tmpDir, "system")
	realWG := wg.NewManagerWithOptions("wg0", tmpDir, systemDir, 20, log)
	wrapped := &backupWGManager{real: realWG}
	manager := NewManagerWithPaths(tmpDir, systemDir, "wg0", peerStorage, wrapped, log)
	return manager, wrapped
}

func TestManager_RestoreConfig(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	backupDir := filepath.Join(tmpDir, "backups")
	systemDir := filepath.Join(tmpDir, "system")
	mkdirTestDirs(t, peersDir, interfacesDir, backupDir, systemDir)

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	manager, _ := newBackupTestManager(t, tmpDir, peerStorage, log)

	systemPath := filepath.Join(systemDir, "wg0.conf")
	if err := os.WriteFile(systemPath, []byte("[Interface]\nPrivateKey = current\n"), 0600); err != nil {
		t.Fatalf("WriteFile system config: %v", err)
	}

	backupName := "wg0.conf-20250613-120000"
	if err := os.WriteFile(filepath.Join(backupDir, backupName), []byte("[Interface]\nPrivateKey = restored\n"), 0600); err != nil {
		t.Fatalf("WriteFile backup: %v", err)
	}

	restored, err := manager.RestoreConfig(backupName)
	if err != nil {
		t.Fatalf("RestoreConfig() error = %v", err)
	}
	if restored != backupName {
		t.Errorf("RestoreConfig() = %q, want %q", restored, backupName)
	}

	data, err := os.ReadFile(systemPath)
	if err != nil {
		t.Fatalf("ReadFile system config: %v", err)
	}
	if !strings.Contains(string(data), "PrivateKey = restored") {
		t.Errorf("system config = %q, want restored content", string(data))
	}
}

func TestManager_RestoreConfig_LatestBackup(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	backupDir := filepath.Join(tmpDir, "backups")
	systemDir := filepath.Join(tmpDir, "system")
	mkdirTestDirs(t, peersDir, interfacesDir, backupDir, systemDir)

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	manager, _ := newBackupTestManager(t, tmpDir, peerStorage, log)

	systemPath := filepath.Join(systemDir, "wg0.conf")
	if err := os.WriteFile(systemPath, []byte("[Interface]\nPrivateKey = current\n"), 0600); err != nil {
		t.Fatalf("WriteFile system config: %v", err)
	}

	oldBackup := filepath.Join(backupDir, "wg0.conf-20250613-100000")
	newBackup := filepath.Join(backupDir, "wg0.conf-20250613-120000")
	if err := os.WriteFile(oldBackup, []byte("[Interface]\nPrivateKey = old\n"), 0600); err != nil {
		t.Fatalf("WriteFile old backup: %v", err)
	}
	if err := os.WriteFile(newBackup, []byte("[Interface]\nPrivateKey = newest\n"), 0600); err != nil {
		t.Fatalf("WriteFile new backup: %v", err)
	}
	oldTime := time.Date(2025, 6, 13, 10, 0, 0, 0, time.UTC)
	newTime := time.Date(2025, 6, 13, 12, 0, 0, 0, time.UTC)
	_ = os.Chtimes(oldBackup, oldTime, oldTime)
	_ = os.Chtimes(newBackup, newTime, newTime)

	restored, err := manager.RestoreConfig("")
	if err != nil {
		t.Fatalf("RestoreConfig() error = %v", err)
	}
	if restored != "wg0.conf-20250613-120000" {
		t.Errorf("RestoreConfig() = %q, want newest backup", restored)
	}

	data, err := os.ReadFile(systemPath)
	if err != nil {
		t.Fatalf("ReadFile system config: %v", err)
	}
	if !strings.Contains(string(data), "PrivateKey = newest") {
		t.Errorf("system config = %q, want newest backup content", string(data))
	}
}

func TestManager_RestoreConfig_NotFound(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	backupDir := filepath.Join(tmpDir, "backups")
	systemDir := filepath.Join(tmpDir, "system")
	mkdirTestDirs(t, peersDir, interfacesDir, backupDir, systemDir)

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	manager, _ := newBackupTestManager(t, tmpDir, peerStorage, log)

	_, err := manager.RestoreConfig("wg0.conf-20250613-120000")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("RestoreConfig() error = %v, want not found", err)
	}
}

func TestManager_RestoreConfig_InvalidName(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	backupDir := filepath.Join(tmpDir, "backups")
	systemDir := filepath.Join(tmpDir, "system")
	mkdirTestDirs(t, peersDir, interfacesDir, backupDir, systemDir)

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	manager, _ := newBackupTestManager(t, tmpDir, peerStorage, log)

	_, err := manager.RestoreConfig("../secrets")
	if err == nil || !strings.Contains(err.Error(), "invalid backup") {
		t.Fatalf("RestoreConfig() error = %v, want invalid backup", err)
	}
}
