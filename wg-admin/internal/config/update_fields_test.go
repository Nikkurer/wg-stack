package config

import (
	"os"
	"path/filepath"
	"testing"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
)

func TestManager_UpdatePeerFields_ClearsEndpoint(t *testing.T) {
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
	wgManager := &mockWGManager{}
	manager := newTestManager(t, tmpDir, peerStorage, wgManager, log)

	publicKey := generateValidPublicKey()
	if err := manager.AddPeer(&storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
		Endpoint:   "203.0.113.1:51820",
	}); err != nil {
		t.Fatalf("AddPeer() error = %v", err)
	}

	empty := ""
	if err := manager.UpdatePeerFields(publicKey, PeerPatch{Endpoint: &empty}); err != nil {
		t.Fatalf("UpdatePeerFields() error = %v", err)
	}

	loaded, err := peerStorage.Load(publicKey)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.Endpoint != "" {
		t.Errorf("Endpoint = %q, want empty", loaded.Endpoint)
	}
}
