package config

import (
	"os"
	"path/filepath"
	"testing"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
	"wg-admin/internal/wg"
)

func newTestManager(t *testing.T, tmpDir string, peerStorage *storage.PeerStorage, wgManager wg.WGManagerInterface, log *logger.Logger) *Manager {
	t.Helper()
	systemDir := filepath.Join(tmpDir, "system")
	return NewManagerWithPaths(tmpDir, systemDir, "wg0", peerStorage, wgManager, log)
}

func mkdirTestDirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("MkdirAll %s: %v", dir, err)
		}
	}
}
