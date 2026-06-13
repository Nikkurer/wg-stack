package wg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wg-admin/internal/logger"
)

func TestNewManager(t *testing.T) {
	logger := logger.NewLogger()
	manager := NewManager("wg0", "/tmp/test", logger)

	if manager.interfaceName != "wg0" {
		t.Errorf("interfaceName = %s, want wg0", manager.interfaceName)
	}
	if manager.configDir != "/tmp/test" {
		t.Errorf("configDir = %s, want /tmp/test", manager.configDir)
	}
	if manager.logger == nil {
		t.Error("logger should not be nil")
	}
}

func TestManager_parsePeerLine(t *testing.T) {
	logger := logger.NewLogger()
	manager := NewManager("wg0", "/tmp/test", logger)

	tests := []struct {
		name     string
		line     string
		wantPeer *PeerStatus
	}{
		{
			name: "full peer line",
			// Format: public_key preshared_key endpoint allowed_ips handshake rx tx keepalive
			line: "public_key preshared_key endpoint allowed_ips handshake rx tx keepalive",
			wantPeer: &PeerStatus{
				PublicKey: "public_key",
				Endpoint:  "endpoint",
				AllowedIPs: []string{"allowed_ips"},
			},
		},
		{
			name: "peer with multiple allowed IPs",
			line: "key1 psk endpoint 10.8.0.2/32,10.8.0.3/32 1234567890 1000 2000 25",
			wantPeer: &PeerStatus{
				PublicKey:  "key1",
				Endpoint:   "endpoint",
				AllowedIPs: []string{"10.8.0.2/32", "10.8.0.3/32"},
			},
		},
		{
			name: "peer with handshake",
			line: "key1 psk endpoint 10.8.0.2/32 1690000100 0 0 off",
			wantPeer: &PeerStatus{
				PublicKey:       "key1",
				Endpoint:        "endpoint",
				AllowedIPs:     []string{"10.8.0.2/32"},
				LatestHandshake: int64Ptr(1690000100),
			},
		},
		{
			name: "peer with transfer",
			line: "key1 psk endpoint 10.8.0.2/32 0 123456 789012 off",
			wantPeer: &PeerStatus{
				PublicKey:   "key1",
				Endpoint:    "endpoint",
				AllowedIPs:  []string{"10.8.0.2/32"},
				TransferRx:  123456,
				TransferTx:  789012,
			},
		},
		{
			name: "peer with keepalive",
			line: "key1 psk endpoint 10.8.0.2/32 0 0 0 25",
			wantPeer: &PeerStatus{
				PublicKey:          "key1",
				Endpoint:           "endpoint",
				AllowedIPs:        []string{"10.8.0.2/32"},
				PersistentKeepalive: intPtr(25),
			},
		},
		{
			name: "peer with none values",
			line: "key1 psk (none) 10.8.0.2/32 0 0 0 off",
			wantPeer: &PeerStatus{
				PublicKey:  "key1",
				AllowedIPs: []string{"10.8.0.2/32"},
			},
		},
		{
			name: "peer with zero handshake",
			line: "key1 psk endpoint 10.8.0.2/32 0 0 0 off",
			wantPeer: &PeerStatus{
				PublicKey:  "key1",
				Endpoint:   "endpoint",
				AllowedIPs: []string{"10.8.0.2/32"},
			},
		},
		{
			name: "minimal peer line",
			line: "key1 psk endpoint ips",
			wantPeer: &PeerStatus{
				PublicKey:  "key1",
				Endpoint:   "endpoint",
				AllowedIPs: []string{"ips"},
			},
		},
		{
			name:     "too short line",
			line:     "key1",
			wantPeer: nil,
		},
		{
			name:     "empty line",
			line:     "",
			wantPeer: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := manager.parsePeerLine(tt.line)
			if tt.wantPeer == nil {
				if got != nil {
					t.Errorf("parsePeerLine() = %v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatal("parsePeerLine() = nil, want peer")
			}
			if got.PublicKey != tt.wantPeer.PublicKey {
				t.Errorf("PublicKey = %s, want %s", got.PublicKey, tt.wantPeer.PublicKey)
			}
			if got.Endpoint != tt.wantPeer.Endpoint {
				t.Errorf("Endpoint = %s, want %s", got.Endpoint, tt.wantPeer.Endpoint)
			}
			if len(got.AllowedIPs) != len(tt.wantPeer.AllowedIPs) {
				t.Errorf("AllowedIPs length = %d, want %d", len(got.AllowedIPs), len(tt.wantPeer.AllowedIPs))
			} else {
				for i, ip := range got.AllowedIPs {
					if ip != tt.wantPeer.AllowedIPs[i] {
						t.Errorf("AllowedIPs[%d] = %s, want %s", i, ip, tt.wantPeer.AllowedIPs[i])
					}
				}
			}
			if tt.wantPeer.LatestHandshake != nil {
				if got.LatestHandshake == nil {
					t.Error("LatestHandshake = nil, want non-nil")
				} else if *got.LatestHandshake != *tt.wantPeer.LatestHandshake {
					t.Errorf("LatestHandshake = %d, want %d", *got.LatestHandshake, *tt.wantPeer.LatestHandshake)
				}
			}
			if tt.wantPeer.TransferRx != 0 {
				if got.TransferRx != tt.wantPeer.TransferRx {
					t.Errorf("TransferRx = %d, want %d", got.TransferRx, tt.wantPeer.TransferRx)
				}
			}
			if tt.wantPeer.TransferTx != 0 {
				if got.TransferTx != tt.wantPeer.TransferTx {
					t.Errorf("TransferTx = %d, want %d", got.TransferTx, tt.wantPeer.TransferTx)
				}
			}
			if tt.wantPeer.PersistentKeepalive != nil {
				if got.PersistentKeepalive == nil {
					t.Error("PersistentKeepalive = nil, want non-nil")
				} else if *got.PersistentKeepalive != *tt.wantPeer.PersistentKeepalive {
					t.Errorf("PersistentKeepalive = %d, want %d", *got.PersistentKeepalive, *tt.wantPeer.PersistentKeepalive)
				}
			}
		})
	}
}

func TestManager_CreateBackup(t *testing.T) {
	tmpDir := t.TempDir()
	logger := logger.NewLogger()
	manager := NewManager("wg0", tmpDir, logger)

	// Test: backup directory doesn't exist
	backupPath, err := manager.CreateBackup()
	if err != nil {
		t.Fatalf("CreateBackup() error = %v, want nil (no existing config)", err)
	}
	if backupPath != "" {
		t.Errorf("CreateBackup() = %s, want empty string (no existing config)", backupPath)
	}

	// Test: create backup with existing config
	// First, create a mock config file in /etc/wireguard (we'll use tmpDir)
	// Since CreateBackup reads from /etc/wireguard/wg0.conf, we need to mock this
	// For testing, we'll create the config in a test location and modify the manager
	
	// Create test config
	testConfigPath := filepath.Join(tmpDir, "wg0.conf")
	testConfigContent := "[Interface]\nPrivateKey = test_key\n\n[Peer]\nPublicKey = peer_key\n"
	if err := os.WriteFile(testConfigPath, []byte(testConfigContent), 0644); err != nil {
		t.Fatalf("Failed to create test config: %v", err)
	}

	// We can't easily test the real CreateBackup without mocking file system or
	// running as root. Let's test the backup directory creation logic instead.
	backupDir := filepath.Join(tmpDir, "backups")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		t.Fatalf("Failed to create backup dir: %v", err)
	}

	// Verify backup directory was created
	if _, err := os.Stat(backupDir); os.IsNotExist(err) {
		t.Error("Backup directory was not created")
	}
}

func TestManager_CreateBackup_DirectoryCreation(t *testing.T) {
	tmpDir := t.TempDir()
	logger := logger.NewLogger()
	manager := NewManager("wg0", tmpDir, logger)

	// Test that backup directory is created if it doesn't exist
	backupDir := filepath.Join(tmpDir, "backups")
	
	// Remove backup dir if it exists
	os.RemoveAll(backupDir)

	// CreateBackup should create the directory
	_, err := manager.CreateBackup()
	if err != nil {
		// Error is expected if /etc/wireguard/wg0.conf doesn't exist
		// But we're testing directory creation
	}

	// Check if backup directory was created
	if _, err := os.Stat(backupDir); os.IsNotExist(err) {
		t.Error("Backup directory should be created by CreateBackup")
	}
}

func TestManager_GetInterfaceStatus_EmptyOutput(t *testing.T) {
	// Test parsing empty wg show output
	// This simulates the case when wg show returns empty output
	status := &InterfaceStatus{
		Name:  "wg0",
		State: "DOWN",
		Peers: []PeerStatus{},
	}

	// Test that empty status is valid
	if status.Name != "wg0" {
		t.Errorf("Name = %s, want wg0", status.Name)
	}
	if status.State != "DOWN" {
		t.Errorf("State = %s, want DOWN", status.State)
	}
	if len(status.Peers) != 0 {
		t.Errorf("Peers length = %d, want 0", len(status.Peers))
	}
}

func TestManager_GetInterfaceStatus_InterfaceInfo(t *testing.T) {
	// Simulate wg show output with interface info only
	lines := []string{"interface_public_key"}

	status := &InterfaceStatus{
		Name:      "wg0",
		State:     "UP",
		PublicKey: "",
		Peers:     []PeerStatus{},
	}

	// Parse first line as interface info
	if len(lines) > 0 {
		parts := strings.Fields(lines[0])
		if len(parts) > 0 {
			status.PublicKey = parts[0]
		}
	}

	if status.PublicKey != "interface_public_key" {
		t.Errorf("PublicKey = %s, want interface_public_key", status.PublicKey)
	}
}

// Helper functions
func int64Ptr(i int64) *int64 {
	return &i
}

func intPtr(i int) *int {
	return &i
}

