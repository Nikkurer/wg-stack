package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
)

func setupConfigManager(t *testing.T) (*Manager, string) {
	t.Helper()

	tmpDir := t.TempDir()
	peersDir := filepath.Join(tmpDir, "peers")
	interfacesDir := filepath.Join(tmpDir, "interfaces")
	systemConfigDir := filepath.Join(tmpDir, "system")
	if err := os.MkdirAll(peersDir, 0755); err != nil {
		t.Fatalf("MkdirAll peers: %v", err)
	}
	if err := os.MkdirAll(interfacesDir, 0755); err != nil {
		t.Fatalf("MkdirAll interfaces: %v", err)
	}

	log := logger.NewLogger()
	peerStorage := storage.NewPeerStorage(peersDir, log)
	wgManager := &mockWGManager{}
	return NewManagerWithPaths(tmpDir, systemConfigDir, "wg0", peerStorage, wgManager, log), tmpDir
}

func TestManager_readBaseConfig_FromBaseConf(t *testing.T) {
	manager, tmpDir := setupConfigManager(t)

	basePath := filepath.Join(tmpDir, "interfaces", "wg0.base.conf")
	baseContent := "[Interface]\nPrivateKey = test_private_key\nAddress = 10.0.0.1/24\nListenPort = 51820\n"
	if err := os.WriteFile(basePath, []byte(baseContent), 0644); err != nil {
		t.Fatalf("WriteFile base conf: %v", err)
	}

	got, err := manager.readBaseConfig()
	if err != nil {
		t.Fatalf("readBaseConfig() error = %v", err)
	}

	if !strings.Contains(got, "PrivateKey = test_private_key") {
		t.Errorf("readBaseConfig() = %q, want interface private key", got)
	}
	if !strings.Contains(got, "Address = 10.0.0.1/24") {
		t.Errorf("readBaseConfig() = %q, want interface address", got)
	}
}

func TestManager_readBaseConfig_ExtractsInterfaceOnly(t *testing.T) {
	manager, tmpDir := setupConfigManager(t)

	basePath := filepath.Join(tmpDir, "interfaces", "wg0.base.conf")
	baseContent := "[Interface]\nPrivateKey = test_private_key\n\n[Peer]\nPublicKey = stale_peer_key\nAllowedIPs = 10.8.0.99/32\n"
	if err := os.WriteFile(basePath, []byte(baseContent), 0644); err != nil {
		t.Fatalf("WriteFile base conf: %v", err)
	}

	got, err := manager.readBaseConfig()
	if err != nil {
		t.Fatalf("readBaseConfig() error = %v", err)
	}

	if !strings.Contains(got, "[Interface]") {
		t.Error("readBaseConfig() should contain [Interface] section")
	}
	if strings.Contains(got, "stale_peer_key") {
		t.Errorf("readBaseConfig() should not include [Peer] from base file, got %q", got)
	}
	if strings.Contains(got, "[Peer]") {
		t.Error("readBaseConfig() should not contain [Peer] section from base file")
	}
}

func TestManager_readBaseConfig_NoFiles_MinimalDefault(t *testing.T) {
	manager, _ := setupConfigManager(t)

	got, err := manager.readBaseConfig()
	if err != nil {
		t.Fatalf("readBaseConfig() error = %v", err)
	}

	if !strings.Contains(got, "[Interface]") {
		t.Errorf("readBaseConfig() = %q, want [Interface] section", got)
	}
	if !strings.Contains(got, "wg0") {
		t.Errorf("readBaseConfig() = %q, want interface name in comment", got)
	}
}

func TestManager_GenerateConfig_UsesBaseConfNotPeerSections(t *testing.T) {
	manager, tmpDir := setupConfigManager(t)

	basePath := filepath.Join(tmpDir, "interfaces", "wg0.base.conf")
	baseContent := "[Interface]\nPrivateKey = base_key\nAddress = 10.0.0.1/24\n\n[Peer]\nPublicKey = orphan_peer\n"
	if err := os.WriteFile(basePath, []byte(baseContent), 0644); err != nil {
		t.Fatalf("WriteFile base conf: %v", err)
	}

	configPath, err := manager.GenerateConfig()
	if err != nil {
		t.Fatalf("GenerateConfig() error = %v", err)
	}

	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile config: %v", err)
	}
	configStr := string(content)

	if strings.Contains(configStr, "orphan_peer") {
		t.Errorf("GenerateConfig() should not include stale peer from base conf: %q", configStr)
	}
	if !strings.Contains(configStr, "PrivateKey = base_key") {
		t.Errorf("GenerateConfig() should include interface from base conf: %q", configStr)
	}
	if strings.Contains(configStr, "Address = 10.0.0.1/24") {
		t.Errorf("GenerateConfig() should omit wg-quick keys for syncconf: %q", configStr)
	}
}

func TestFilterInterfaceSectionForSyncconf(t *testing.T) {
	input := `[Interface]
PrivateKey = secret
Address = 10.7.0.1/24
ListenPort = 51820
PostUp = iptables -A FORWARD -i wg0 -j ACCEPT
`
	got := filterInterfaceSectionForSyncconf(input)

	if !strings.Contains(got, "PrivateKey = secret") {
		t.Errorf("filterInterfaceSectionForSyncconf() = %q, want PrivateKey", got)
	}
	if !strings.Contains(got, "ListenPort = 51820") {
		t.Errorf("filterInterfaceSectionForSyncconf() = %q, want ListenPort", got)
	}
	if strings.Contains(got, "Address") {
		t.Errorf("filterInterfaceSectionForSyncconf() = %q, should not contain Address", got)
	}
	if strings.Contains(got, "PostUp") {
		t.Errorf("filterInterfaceSectionForSyncconf() = %q, should not contain PostUp", got)
	}
}
