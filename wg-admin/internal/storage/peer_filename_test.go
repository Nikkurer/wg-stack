package storage

import (
	"os"
	"path/filepath"
	"testing"

	"wg-admin/internal/logger"
)

func TestPeerStorage_LegacyFilenameMigration(t *testing.T) {
	tmpDir := t.TempDir()
	log := logger.NewLogger()
	store := NewPeerStorage(tmpDir, log)

	publicKey := generateValidPublicKey()

	legacyPath := legacyPeerFilePath(tmpDir, publicKey)
	data := `{"public_key":"` + publicKey + `","allowed_ips":["10.8.0.2/32"]}`
	if err := os.WriteFile(legacyPath, []byte(data), 0600); err != nil {
		t.Fatalf("WriteFile legacy: %v", err)
	}

	loaded, err := store.Load(publicKey)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.PublicKey != publicKey {
		t.Errorf("PublicKey = %q, want %q", loaded.PublicKey, publicKey)
	}

	if _, err := os.Stat(peerFilePath(tmpDir, publicKey)); err != nil {
		t.Fatalf("hashed peer file should exist after migration: %v", err)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("legacy peer file should be removed, stat err = %v", err)
	}
}

func TestPeerStorage_SaveUsesHashedFilename(t *testing.T) {
	tmpDir := t.TempDir()
	log := logger.NewLogger()
	store := NewPeerStorage(tmpDir, log)

	publicKey := generateValidPublicKey()
	if err := store.Save(&Peer{
		PublicKey:  publicKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	hashedPath := peerFilePath(tmpDir, publicKey)
	if filepath.Base(hashedPath) == publicKey+".json" {
		t.Fatal("expected hashed filename, got legacy format")
	}
	if _, err := os.Stat(hashedPath); err != nil {
		t.Fatalf("hashed file missing: %v", err)
	}
}
