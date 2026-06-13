package storage

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"wg-admin/internal/logger"
)

// Note: base64 is already imported above

// generateValidPublicKey generates a valid WireGuard public key for testing
func generateValidPublicKey() string {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func TestPeerStorage_SaveAndLoad(t *testing.T) {
	tmpDir := t.TempDir()
	logger := logger.NewLogger()
	storage := NewPeerStorage(tmpDir, logger)

	publicKey := generateValidPublicKey()
	peer := &Peer{
		PublicKey:          publicKey,
		AllowedIPs:        []string{"10.8.0.2/32"},
		PersistentKeepalive: intPtr(25),
		Description:       "Test peer",
		Endpoint:          "192.168.1.1:51820",
	}

	// Test Save
	if err := storage.Save(peer); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	// Verify file exists
	filename := filepath.Join(tmpDir, publicKey+".json")
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		t.Fatalf("Peer file was not created: %s", filename)
	}

	// Test Load
	loadedPeer, err := storage.Load(publicKey)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// Verify data
	if loadedPeer.PublicKey != peer.PublicKey {
		t.Errorf("PublicKey = %v, want %v", loadedPeer.PublicKey, peer.PublicKey)
	}
	if len(loadedPeer.AllowedIPs) != len(peer.AllowedIPs) {
		t.Errorf("AllowedIPs length = %v, want %v", len(loadedPeer.AllowedIPs), len(peer.AllowedIPs))
	}
	if loadedPeer.AllowedIPs[0] != peer.AllowedIPs[0] {
		t.Errorf("AllowedIPs[0] = %v, want %v", loadedPeer.AllowedIPs[0], peer.AllowedIPs[0])
	}
	if loadedPeer.Description != peer.Description {
		t.Errorf("Description = %v, want %v", loadedPeer.Description, peer.Description)
	}
	if loadedPeer.Endpoint != peer.Endpoint {
		t.Errorf("Endpoint = %v, want %v", loadedPeer.Endpoint, peer.Endpoint)
	}
	if loadedPeer.PersistentKeepalive == nil || *loadedPeer.PersistentKeepalive != *peer.PersistentKeepalive {
		t.Errorf("PersistentKeepalive = %v, want %v", loadedPeer.PersistentKeepalive, peer.PersistentKeepalive)
	}
}

func TestPeerStorage_LoadNotFound(t *testing.T) {
	tmpDir := t.TempDir()
	logger := logger.NewLogger()
	storage := NewPeerStorage(tmpDir, logger)

	publicKey := generateValidPublicKey()
	_, err := storage.Load(publicKey)
	if err == nil {
		t.Fatal("Load() should return error for non-existent peer")
	}
}

func TestPeerStorage_Delete(t *testing.T) {
	tmpDir := t.TempDir()
	logger := logger.NewLogger()
	storage := NewPeerStorage(tmpDir, logger)

	publicKey := generateValidPublicKey()
	peer := &Peer{
		PublicKey:   publicKey,
		AllowedIPs:  []string{"10.8.0.2/32"},
	}

	// Save peer
	if err := storage.Save(peer); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	// Verify exists
	if !storage.Exists(publicKey) {
		t.Fatal("Peer should exist before deletion")
	}

	// Delete peer
	if err := storage.Delete(publicKey); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	// Verify deleted
	if storage.Exists(publicKey) {
		t.Fatal("Peer should not exist after deletion")
	}

	// Try to delete again (should fail)
	if err := storage.Delete(publicKey); err == nil {
		t.Fatal("Delete() should return error for non-existent peer")
	}
}

func TestPeerStorage_ListAll(t *testing.T) {
	tmpDir := t.TempDir()
	logger := logger.NewLogger()
	storage := NewPeerStorage(tmpDir, logger)

	// Create multiple peers with unique keys
	key1 := make([]byte, 32)
	key2 := make([]byte, 32)
	key3 := make([]byte, 32)
	for i := range key1 {
		key1[i] = byte(i)
		key2[i] = byte(i + 32)
		key3[i] = byte(i + 64)
	}

	peers := []*Peer{
		{
			PublicKey:  base64.StdEncoding.EncodeToString(key1),
			AllowedIPs: []string{"10.8.0.2/32"},
		},
		{
			PublicKey:  base64.StdEncoding.EncodeToString(key2),
			AllowedIPs: []string{"10.8.0.3/32"},
		},
		{
			PublicKey:  base64.StdEncoding.EncodeToString(key3),
			AllowedIPs: []string{"10.8.0.4/32"},
		},
	}

	for _, peer := range peers {
		if err := storage.Save(peer); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
	}

	// List all
	listedPeers, err := storage.ListAll()
	if err != nil {
		t.Fatalf("ListAll() error = %v", err)
	}

	if len(listedPeers) != len(peers) {
		t.Errorf("ListAll() returned %d peers, want %d", len(listedPeers), len(peers))
	}

	// Verify all peers are present
	peerMap := make(map[string]bool)
	for _, peer := range listedPeers {
		peerMap[peer.PublicKey] = true
	}

	for _, peer := range peers {
		if !peerMap[peer.PublicKey] {
			t.Errorf("Peer %s not found in list", peer.PublicKey)
		}
	}
}

func TestPeerStorage_Exists(t *testing.T) {
	tmpDir := t.TempDir()
	logger := logger.NewLogger()
	storage := NewPeerStorage(tmpDir, logger)

	publicKey := generateValidPublicKey()

	// Should not exist initially
	if storage.Exists(publicKey) {
		t.Fatal("Peer should not exist initially")
	}

	// Save peer
	peer := &Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}
	if err := storage.Save(peer); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	// Should exist now
	if !storage.Exists(publicKey) {
		t.Fatal("Peer should exist after save")
	}
}

func TestPeerStorage_ListAll_SkipsCorruptFiles(t *testing.T) {
	tmpDir := t.TempDir()
	logger := logger.NewLogger()
	storage := NewPeerStorage(tmpDir, logger)

	publicKey := generateValidPublicKey()
	if err := storage.Save(&Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	corruptPath := filepath.Join(tmpDir, "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{not valid json"), 0644); err != nil {
		t.Fatalf("WriteFile corrupt: %v", err)
	}

	listed, err := storage.ListAll()
	if err != nil {
		t.Fatalf("ListAll() error = %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("ListAll() returned %d peers, want 1 (corrupt file skipped)", len(listed))
	}
	if listed[0].PublicKey != publicKey {
		t.Errorf("ListAll()[0].PublicKey = %q, want %q", listed[0].PublicKey, publicKey)
	}
}

func intPtr(i int) *int {
	return &i
}

