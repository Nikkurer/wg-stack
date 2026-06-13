package config

import (
	"path/filepath"
	"testing"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
)

func TestManager_AddPeer_RejectsOverlappingAllowedIPs(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	mkdirTestDirs(t, peersDir, interfacesDir)

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	manager := newTestManager(t, tmpDir, peerStorage, &mockWGManager{}, log)

	key1 := generateValidPublicKey()
	key2 := generateValidPublicKey()

	if err := manager.AddPeer(&storage.Peer{
		PublicKey:  key1,
		AllowedIPs: []string{"10.8.0.0/24"},
	}); err != nil {
		t.Fatalf("AddPeer() first peer error = %v", err)
	}

	if err := manager.AddPeer(&storage.Peer{
		PublicKey:  key2,
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err == nil {
		t.Fatal("AddPeer() should reject overlapping allowed_ips")
	}
}
