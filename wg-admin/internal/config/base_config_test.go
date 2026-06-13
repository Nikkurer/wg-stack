package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManager_EnsureBaseConfig_FromSystemConfig(t *testing.T) {
	manager, tmpDir := setupConfigManager(t)

	systemDir := filepath.Join(tmpDir, "system")
	if err := os.MkdirAll(systemDir, 0755); err != nil {
		t.Fatalf("MkdirAll system: %v", err)
	}
	systemConfig := filepath.Join(systemDir, "wg0.conf")
	systemContent := "[Interface]\nPrivateKey = imported\n\n[Peer]\nPublicKey = stale\n"
	if err := os.WriteFile(systemConfig, []byte(systemContent), 0600); err != nil {
		t.Fatalf("WriteFile system config: %v", err)
	}
	if err := manager.EnsureBaseConfig(); err != nil {
		t.Fatalf("EnsureBaseConfig() error = %v", err)
	}

	basePath := filepath.Join(tmpDir, "interfaces", "wg0.base.conf")
	data, err := os.ReadFile(basePath)
	if err != nil {
		t.Fatalf("ReadFile base config: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "PrivateKey = imported") {
		t.Errorf("base config = %q, want imported private key", content)
	}
	if strings.Contains(content, "stale") {
		t.Errorf("base config should not include peer sections: %q", content)
	}
}
