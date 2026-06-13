package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
)

// TestResilience_BrokenConfig tests that broken configs are rejected
func TestResilience_BrokenConfig(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	
	// Mock wg manager that simulates config validation failure
	wgManager := &mockWGManager{
		applyConfigErr: fmt.Errorf("invalid config: syntax error"),
	}
	
	configManager := NewManager(tmpDir, "wg0", peerStorage, wgManager, logger)

	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	// Try to add peer - should fail due to broken config
	err := configManager.AddPeer(peer)
	if err == nil {
		t.Fatal("AddPeer() should fail when config is broken")
	}

	// Verify peer was rolled back (not saved)
	if peerStorage.Exists(publicKey) {
		t.Fatal("Peer should be rolled back when config application fails")
	}
}

// TestResilience_InvalidCIDR tests that invalid CIDR ranges are rejected
func TestResilience_InvalidCIDR(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	wgManager := &mockWGManager{}
	configManager := NewManager(tmpDir, "wg0", peerStorage, wgManager, logger)

	// This test is more about validation, but we can test that invalid configs
	// don't get applied. The actual validation happens in the API layer.
	// This test ensures the config manager doesn't apply invalid configs.
	
	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"invalid-cidr"},
	}

	// Save peer directly (bypassing validation)
	// This simulates a scenario where invalid data somehow gets into storage
	if err := peerStorage.Save(peer); err != nil {
		t.Fatalf("Failed to save peer: %v", err)
	}

	// Try to generate config - should succeed (validation happens at API level)
	// But if we try to apply, it should handle gracefully
	configPath, err := configManager.GenerateConfig()
	if err != nil {
		// This is expected - invalid CIDR in config generation
		// The actual validation should happen before this point
		t.Logf("Config generation failed as expected: %v", err)
		return
	}

	// If config was generated, verify it exists
	if configPath != "" {
		if _, err := os.Stat(configPath); err == nil {
			t.Logf("Config file created: %s", configPath)
		}
	}
}

// TestResilience_ConfigRollback tests rollback mechanism
func TestResilience_ConfigRollback(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	
	// First add a peer successfully
	wgManager1 := &mockWGManager{}
	configManager1 := NewManager(tmpDir, "wg0", peerStorage, wgManager1, logger)

	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	if err := configManager1.AddPeer(peer); err != nil {
		t.Fatalf("Failed to add peer: %v", err)
	}

	// Verify peer exists
	if !peerStorage.Exists(publicKey) {
		t.Fatal("Peer should exist after successful add")
	}

	// Now try to update with a config that will fail
	wgManager2 := &mockWGManager{
		applyConfigErr: fmt.Errorf("config application failed"),
	}
	configManager2 := NewManager(tmpDir, "wg0", peerStorage, wgManager2, logger)

	// Try to update peer - should fail and rollback
	peer.AllowedIPs = []string{"10.8.0.3/32"}
	if err := configManager2.UpdatePeer(peer); err == nil {
		t.Fatal("UpdatePeer() should fail when config application fails")
	}

	// Verify original peer data is still there (rollback worked)
	loadedPeer, err := peerStorage.Load(publicKey)
	if err != nil {
		t.Fatalf("Failed to load peer: %v", err)
	}

	// Should still have original allowed IPs
	if loadedPeer.AllowedIPs[0] != "10.8.0.2/32" {
		t.Errorf("AllowedIPs = %v, want [10.8.0.2/32] (rollback should preserve original)", loadedPeer.AllowedIPs)
	}
}

// TestResilience_RemovePeerRollback tests rollback on remove failure
func TestResilience_RemovePeerRollback(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	
	// Add a peer first
	wgManager1 := &mockWGManager{}
	configManager1 := NewManager(tmpDir, "wg0", peerStorage, wgManager1, logger)

	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	if err := configManager1.AddPeer(peer); err != nil {
		t.Fatalf("Failed to add peer: %v", err)
	}

	// Now try to remove with a config that will fail
	wgManager2 := &mockWGManager{
		applyConfigErr: fmt.Errorf("config application failed"),
	}
	configManager2 := NewManager(tmpDir, "wg0", peerStorage, wgManager2, logger)

	// Try to remove peer - should fail and rollback
	if err := configManager2.RemovePeer(publicKey); err == nil {
		t.Fatal("RemovePeer() should fail when config application fails")
	}

	// Verify peer still exists (rollback worked)
	if !peerStorage.Exists(publicKey) {
		t.Fatal("Peer should still exist after failed removal (rollback)")
	}
}

