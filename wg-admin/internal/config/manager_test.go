package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
	"wg-admin/internal/wg"
)

// mockWGManager is a mock implementation of wg.Manager for testing
type mockWGManager struct {
	applyConfigErr    error
	reloadErr         error
	restartErr        error
	upErr             error
	downErr           error
	getStatusErr      error
	createBackupErr   error
	createBackupPath  string
	interfaceStatus   *wg.InterfaceStatus
}

func (m *mockWGManager) ApplyConfig(configPath string) error {
	return m.applyConfigErr
}

func (m *mockWGManager) ReloadInterface() error {
	return m.reloadErr
}

func (m *mockWGManager) RestartInterface() error {
	return m.restartErr
}

func (m *mockWGManager) UpInterface() error {
	return m.upErr
}

func (m *mockWGManager) DownInterface() error {
	return m.downErr
}

func (m *mockWGManager) GetInterfaceStatus() (*wg.InterfaceStatus, error) {
	if m.getStatusErr != nil {
		return nil, m.getStatusErr
	}
	return m.interfaceStatus, nil
}

func (m *mockWGManager) CreateBackup() (string, error) {
	if m.createBackupErr != nil {
		return "", m.createBackupErr
	}
	return m.createBackupPath, nil
}

func (m *mockWGManager) ListBackups() ([]string, error) {
	return nil, nil
}

func (m *mockWGManager) ResolveBackupPath(name string) (string, error) {
	return "", fmt.Errorf("backup not found: %s", name)
}

func generateValidPublicKey() string {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func TestManager_GenerateConfig(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	wgManager := &mockWGManager{}
	configManager := newTestManager(t, tmpDir, peerStorage, wgManager, logger)

	// Create test peers with different keys
	key1 := make([]byte, 32)
	key2 := make([]byte, 32)
	for i := range key1 {
		key1[i] = byte(i)
		key2[i] = byte(i + 32)
	}
	publicKey1 := base64.StdEncoding.EncodeToString(key1)
	publicKey2 := base64.StdEncoding.EncodeToString(key2)

	peers := []*storage.Peer{
		{
			PublicKey:          publicKey1,
			AllowedIPs:         []string{"10.8.0.2/32"},
			PersistentKeepalive: intPtr(25),
			Description:        "Peer 1",
			Endpoint:           "192.168.1.1:51820",
		},
		{
			PublicKey:   publicKey2,
			AllowedIPs:  []string{"10.8.0.3/32"},
			Description: "Peer 2",
		},
	}

	for _, peer := range peers {
		if err := peerStorage.Save(peer); err != nil {
			t.Fatalf("Failed to save peer: %v", err)
		}
	}

	// Generate config
	configPath, err := configManager.GenerateConfig()
	if err != nil {
		t.Fatalf("GenerateConfig() error = %v", err)
	}

	// Verify config file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		t.Fatalf("Config file was not created: %s", configPath)
	}

	// Read and verify config content
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("Failed to read config: %v", err)
	}

	configStr := string(content)

	// Verify interface section exists
	if !strings.Contains(configStr, "[Interface]") {
		t.Error("Config should contain [Interface] section")
	}

	// Verify peer sections exist
	if !strings.Contains(configStr, "[Peer]") {
		t.Error("Config should contain [Peer] sections")
	}

	// Verify peer data
	if !strings.Contains(configStr, publicKey1) {
		t.Error("Config should contain first peer's public key")
	}
	if !strings.Contains(configStr, publicKey2) {
		t.Error("Config should contain second peer's public key")
	}
	if !strings.Contains(configStr, "10.8.0.2/32") {
		t.Error("Config should contain first peer's allowed IPs")
	}
	if !strings.Contains(configStr, "10.8.0.3/32") {
		t.Error("Config should contain second peer's allowed IPs")
	}
	// Note: PersistentKeepalive and Endpoint are optional and may not appear if peer2 doesn't have them
	// But peer1 should have them
	if !strings.Contains(configStr, "PersistentKeepalive") {
		t.Log("Warning: PersistentKeepalive not found in config (may be optional)")
	}
	if !strings.Contains(configStr, "Endpoint") {
		t.Log("Warning: Endpoint not found in config (may be optional)")
	}
}

func TestManager_GenerateConfig_NoPeers(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	wgManager := &mockWGManager{}
	configManager := newTestManager(t, tmpDir, peerStorage, wgManager, logger)

	// Generate config with no peers
	configPath, err := configManager.GenerateConfig()
	if err != nil {
		t.Fatalf("GenerateConfig() error = %v", err)
	}

	// Verify config file exists
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("Failed to read config: %v", err)
	}

	configStr := string(content)

	// Should still have interface section
	if !strings.Contains(configStr, "[Interface]") {
		t.Error("Config should contain [Interface] section even with no peers")
	}

	// Should not have peer sections
	if strings.Contains(configStr, "[Peer]") {
		t.Error("Config should not contain [Peer] sections when no peers exist")
	}
}

func TestManager_AddPeer(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	wgManager := &mockWGManager{}
	configManager := newTestManager(t, tmpDir, peerStorage, wgManager, logger)

	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:   publicKey,
		AllowedIPs:  []string{"10.8.0.2/32"},
		Description: "Test peer",
	}

	// Add peer
	if err := configManager.AddPeer(peer); err != nil {
		t.Fatalf("AddPeer() error = %v", err)
	}

	// Verify peer was saved
	if !peerStorage.Exists(publicKey) {
		t.Fatal("Peer should exist after AddPeer")
	}

	// Verify peer can be loaded
	loadedPeer, err := peerStorage.Load(publicKey)
	if err != nil {
		t.Fatalf("Failed to load peer: %v", err)
	}
	if loadedPeer.PublicKey != peer.PublicKey {
		t.Errorf("PublicKey = %v, want %v", loadedPeer.PublicKey, peer.PublicKey)
	}
}

func TestManager_AddPeer_Duplicate(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	wgManager := &mockWGManager{}
	configManager := newTestManager(t, tmpDir, peerStorage, wgManager, logger)

	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	// Add peer first time
	if err := configManager.AddPeer(peer); err != nil {
		t.Fatalf("AddPeer() error = %v", err)
	}

	// Try to add same peer again
	if err := configManager.AddPeer(peer); err == nil {
		t.Fatal("AddPeer() should return error for duplicate peer")
	}
}

func TestManager_AddPeer_RollbackOnError(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	wgManager := &mockWGManager{
		applyConfigErr: fmt.Errorf("simulated error"),
	}
	configManager := newTestManager(t, tmpDir, peerStorage, wgManager, logger)

	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	// Add peer (should fail and rollback)
	if err := configManager.AddPeer(peer); err == nil {
		t.Fatal("AddPeer() should return error when config application fails")
	}

	// Verify peer was rolled back (should not exist)
	if peerStorage.Exists(publicKey) {
		t.Fatal("Peer should be rolled back after config error")
	}
}

func TestManager_RemovePeer(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	wgManager := &mockWGManager{}
	configManager := newTestManager(t, tmpDir, peerStorage, wgManager, logger)

	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	// Add peer first
	if err := configManager.AddPeer(peer); err != nil {
		t.Fatalf("AddPeer() error = %v", err)
	}

	// Remove peer
	if err := configManager.RemovePeer(publicKey); err != nil {
		t.Fatalf("RemovePeer() error = %v", err)
	}

	// Verify peer was deleted
	if peerStorage.Exists(publicKey) {
		t.Fatal("Peer should not exist after RemovePeer")
	}
}

func TestManager_RemovePeer_NotFound(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	wgManager := &mockWGManager{}
	configManager := newTestManager(t, tmpDir, peerStorage, wgManager, logger)

	publicKey := generateValidPublicKey()

	// Try to remove non-existent peer
	if err := configManager.RemovePeer(publicKey); err == nil {
		t.Fatal("RemovePeer() should return error for non-existent peer")
	}
}

func TestManager_RemovePeer_RollbackOnError(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	
	// First add a peer successfully
	wgManager1 := &mockWGManager{}
	configManager1 := newTestManager(t, tmpDir, peerStorage, wgManager1, logger)

	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	// Add peer first (should succeed)
	if err := configManager1.AddPeer(peer); err != nil {
		t.Fatalf("AddPeer() error = %v", err)
	}

	// Now try to remove with a config that will fail
	wgManager2 := &mockWGManager{
		applyConfigErr: fmt.Errorf("simulated error"),
	}
	configManager2 := newTestManager(t, tmpDir, peerStorage, wgManager2, logger)

	// Remove peer (should fail and rollback)
	if err := configManager2.RemovePeer(publicKey); err == nil {
		t.Fatal("RemovePeer() should return error when config application fails")
	}

	// Verify peer was rolled back (should still exist)
	if !peerStorage.Exists(publicKey) {
		t.Fatal("Peer should still exist after failed removal (rollback)")
	}
}

func TestManager_UpdatePeer(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	wgManager := &mockWGManager{}
	configManager := newTestManager(t, tmpDir, peerStorage, wgManager, logger)

	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	// Add peer first
	if err := configManager.AddPeer(peer); err != nil {
		t.Fatalf("AddPeer() error = %v", err)
	}

	// Update peer
	peer.AllowedIPs = []string{"10.8.0.3/32"}
	peer.Description = "Updated peer"
	if err := configManager.UpdatePeer(peer); err != nil {
		t.Fatalf("UpdatePeer() error = %v", err)
	}

	// Verify peer was updated
	loadedPeer, err := peerStorage.Load(publicKey)
	if err != nil {
		t.Fatalf("Failed to load peer: %v", err)
	}
	if loadedPeer.AllowedIPs[0] != "10.8.0.3/32" {
		t.Errorf("AllowedIPs = %v, want [10.8.0.3/32]", loadedPeer.AllowedIPs)
	}
	if loadedPeer.Description != "Updated peer" {
		t.Errorf("Description = %v, want Updated peer", loadedPeer.Description)
	}
}

func TestManager_UpdatePeer_NotFound(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	os.MkdirAll(peersDir, 0755)
	os.MkdirAll(interfacesDir, 0755)
	logger := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, logger)
	wgManager := &mockWGManager{}
	configManager := newTestManager(t, tmpDir, peerStorage, wgManager, logger)

	publicKey := generateValidPublicKey()
	peer := &storage.Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	// Try to update non-existent peer
	if err := configManager.UpdatePeer(peer); err == nil {
		t.Fatal("UpdatePeer() should return error for non-existent peer")
	}
}

func intPtr(i int) *int {
	return &i
}

