package config

import (
	"os"
	"path/filepath"
	"testing"

	"wg-admin/internal/ippool"
	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
)

func TestManager_AddPeer_AutoAllocateIP(t *testing.T) {
	tmpDir := t.TempDir()
	systemDir := filepath.Join(tmpDir, "system")
	mkdirTestDirs(t, filepath.Join(tmpDir, "peers"), filepath.Join(tmpDir, "interfaces"), systemDir)

	basePath := filepath.Join(tmpDir, "interfaces", "wg0.base.conf")
	if err := os.WriteFile(basePath, []byte(`[Interface]
PrivateKey = testkey
Address = 10.245.80.1/24
ListenPort = 51820
`), 0600); err != nil {
		t.Fatalf("WriteFile base conf: %v", err)
	}

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(filepath.Join(tmpDir, "peers"), log)
	wgManager := &mockWGManager{}
	manager := NewManagerWithPaths(tmpDir, systemDir, "wg0", peerStorage, wgManager, log, ippool.Config{})

	peer := &storage.Peer{PublicKey: generateValidPublicKey()}
	if err := manager.AddPeer(peer); err != nil {
		t.Fatalf("AddPeer() error = %v", err)
	}

	saved, err := peerStorage.Load(peer.PublicKey)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(saved.AllowedIPs) != 1 || saved.AllowedIPs[0] != "10.245.80.2/32" {
		t.Fatalf("AllowedIPs = %v, want [10.245.80.2/32]", saved.AllowedIPs)
	}
}
