package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
)

type trackingWGManager struct {
	mockWGManager
	backupCalls   int
	applyCalls    int
	lastApplyPath string
}

func (m *trackingWGManager) CreateBackup() (string, error) {
	m.backupCalls++
	return m.createBackupPath, m.createBackupErr
}

func (m *trackingWGManager) ApplyConfig(configPath string) error {
	m.applyCalls++
	m.lastApplyPath = configPath
	return m.applyConfigErr
}

func TestManager_ApplyConfig_InvokesBackupAndApply(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	if err := os.MkdirAll(peersDir, 0755); err != nil {
		t.Fatalf("MkdirAll peers: %v", err)
	}
	if err := os.MkdirAll(interfacesDir, 0755); err != nil {
		t.Fatalf("MkdirAll interfaces: %v", err)
	}

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	wgManager := &trackingWGManager{}
	manager := NewManagerWithPaths(tmpDir, filepath.Join(tmpDir, "system"), "wg0", peerStorage, wgManager, log)

	if err := manager.ApplyConfig(); err != nil {
		t.Fatalf("ApplyConfig() error = %v", err)
	}

	if wgManager.backupCalls != 1 {
		t.Errorf("CreateBackup calls = %d, want 1", wgManager.backupCalls)
	}
	if wgManager.applyCalls != 1 {
		t.Errorf("ApplyConfig calls = %d, want 1", wgManager.applyCalls)
	}
	if wgManager.lastApplyPath == "" {
		t.Fatal("ApplyConfig should receive generated config path")
	}

	wantSuffix := filepath.Join("interfaces", "wg0.conf.tmp")
	if !strings.HasSuffix(wgManager.lastApplyPath, wantSuffix) {
		t.Errorf("ApplyConfig path = %q, want suffix %q", wgManager.lastApplyPath, wantSuffix)
	}

	finalPath := filepath.Join(tmpDir, "system", "wg0.conf")
	if _, err := os.Stat(finalPath); err != nil {
		t.Errorf("final config path should exist after apply: %v", err)
	}
}
