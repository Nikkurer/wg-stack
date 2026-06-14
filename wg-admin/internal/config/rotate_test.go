package config

import (
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
)

func generateSecondValidPublicKey() string {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 32)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func TestManager_RotatePeer(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	mkdirTestDirs(t, peersDir, interfacesDir)

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	configManager := newTestManager(t, tmpDir, peerStorage, &mockWGManager{}, log)

	oldKey := generateValidPublicKey()
	newKey := generateSecondValidPublicKey()
	keepalive := 25
	peer := &storage.Peer{
		PublicKey:           oldKey,
		AllowedIPs:          []string{"10.8.0.2/32"},
		PersistentKeepalive: &keepalive,
		Description:         "Device",
		Endpoint:            "1.2.3.4:51820",
	}

	if err := configManager.AddPeer(peer); err != nil {
		t.Fatalf("AddPeer() error = %v", err)
	}

	if err := configManager.RotatePeer(oldKey, newKey); err != nil {
		t.Fatalf("RotatePeer() error = %v", err)
	}

	if peerStorage.Exists(oldKey) {
		t.Fatal("old peer should not exist after rotation")
	}
	if !peerStorage.Exists(newKey) {
		t.Fatal("new peer should exist after rotation")
	}

	rotated, err := peerStorage.Load(newKey)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if rotated.PublicKey != newKey {
		t.Errorf("PublicKey = %q, want %q", rotated.PublicKey, newKey)
	}
	if rotated.Description != peer.Description {
		t.Errorf("Description = %q, want %q", rotated.Description, peer.Description)
	}
	if rotated.Endpoint != peer.Endpoint {
		t.Errorf("Endpoint = %q, want %q", rotated.Endpoint, peer.Endpoint)
	}
	if rotated.AllowedIPs[0] != peer.AllowedIPs[0] {
		t.Errorf("AllowedIPs = %v, want %v", rotated.AllowedIPs, peer.AllowedIPs)
	}
	if rotated.PersistentKeepalive == nil || *rotated.PersistentKeepalive != keepalive {
		t.Errorf("PersistentKeepalive = %v, want %d", rotated.PersistentKeepalive, keepalive)
	}
}

func TestManager_RotatePeer_OldNotFound(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	mkdirTestDirs(t, peersDir, interfacesDir)

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	configManager := newTestManager(t, tmpDir, peerStorage, &mockWGManager{}, log)

	err := configManager.RotatePeer(generateValidPublicKey(), generateSecondValidPublicKey())
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("RotatePeer() error = %v, want not found", err)
	}
}

func TestManager_RotatePeer_NewAlreadyExists(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	mkdirTestDirs(t, peersDir, interfacesDir)

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	configManager := newTestManager(t, tmpDir, peerStorage, &mockWGManager{}, log)

	oldKey := generateValidPublicKey()
	newKey := generateSecondValidPublicKey()

	for _, key := range []struct {
		key string
		ip  string
	}{
		{oldKey, "10.8.0.2/32"},
		{newKey, "10.8.0.3/32"},
	} {
		if err := configManager.AddPeer(&storage.Peer{
			PublicKey:  key.key,
			AllowedIPs: []string{key.ip},
		}); err != nil {
			t.Fatalf("AddPeer(%s) error = %v", key.key, err)
		}
	}

	err := configManager.RotatePeer(oldKey, newKey)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("RotatePeer() error = %v, want already exists", err)
	}
	if !peerStorage.Exists(oldKey) {
		t.Fatal("old peer should still exist after failed rotation")
	}
}

func TestManager_RotatePeer_RollbackOnError(t *testing.T) {
	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	mkdirTestDirs(t, peersDir, interfacesDir)

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	wgManager := &mockWGManager{applyConfigErr: fmt.Errorf("simulated error")}
	configManager := newTestManager(t, tmpDir, peerStorage, wgManager, log)

	oldKey := generateValidPublicKey()
	newKey := generateSecondValidPublicKey()
	if err := peerStorage.Save(&storage.Peer{
		PublicKey:  oldKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	if err := configManager.RotatePeer(oldKey, newKey); err == nil {
		t.Fatal("RotatePeer() should fail when apply config fails")
	}

	if !peerStorage.Exists(oldKey) {
		t.Fatal("old peer should be restored after rollback")
	}
	if peerStorage.Exists(newKey) {
		t.Fatal("new peer should be removed after rollback")
	}
}
