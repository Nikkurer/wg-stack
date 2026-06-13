package wg

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"wg-admin/internal/logger"
)

type Manager struct {
	interfaceName string
	configDir     string
	logger        *logger.Logger
}

type PeerStatus struct {
	PublicKey        string   `json:"public_key"`
	AllowedIPs       []string `json:"allowed_ips"`
	LatestHandshake  *int64   `json:"latest_handshake,omitempty"`
	TransferRx       int64    `json:"transfer_rx"`
	TransferTx       int64    `json:"transfer_tx"`
	Endpoint         string   `json:"endpoint,omitempty"`
	PersistentKeepalive *int  `json:"persistent_keepalive,omitempty"`
}

type InterfaceStatus struct {
	Name      string        `json:"name"`
	PublicKey string        `json:"public_key"`
	State     string        `json:"state"` // UP or DOWN
	Peers     []PeerStatus  `json:"peers"`
}

func NewManager(interfaceName, configDir string, logger *logger.Logger) *Manager {
	return &Manager{
		interfaceName: interfaceName,
		configDir:     configDir,
		logger:        logger,
	}
}

// ApplyConfig applies configuration using wg syncconf
func (m *Manager) ApplyConfig(configPath string) error {
	m.logger.Info("Applying WireGuard configuration", "interface", m.interfaceName, "config", configPath)

	cmd := exec.Command("wg", "syncconf", m.interfaceName, configPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("wg syncconf failed: %w, output: %s", err, string(output))
	}

	m.logger.Info("Configuration applied successfully")
	return nil
}

// ReloadInterface reloads the interface using systemctl
func (m *Manager) ReloadInterface() error {
	m.logger.Info("Reloading WireGuard interface", "interface", m.interfaceName)

	cmd := exec.Command("systemctl", "reload", fmt.Sprintf("wg-quick@%s", m.interfaceName))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl reload failed: %w, output: %s", err, string(output))
	}

	m.logger.Info("Interface reloaded successfully")
	return nil
}

// RestartInterface restarts the interface
func (m *Manager) RestartInterface() error {
	m.logger.Info("Restarting WireGuard interface", "interface", m.interfaceName)

	cmd := exec.Command("systemctl", "restart", fmt.Sprintf("wg-quick@%s", m.interfaceName))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl restart failed: %w, output: %s", err, string(output))
	}

	m.logger.Info("Interface restarted successfully")
	return nil
}

// UpInterface brings the interface up
func (m *Manager) UpInterface() error {
	m.logger.Info("Bringing WireGuard interface up", "interface", m.interfaceName)

	cmd := exec.Command("wg-quick", "up", m.interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("wg-quick up failed: %w, output: %s", err, string(output))
	}

	m.logger.Info("Interface brought up successfully")
	return nil
}

// DownInterface brings the interface down
func (m *Manager) DownInterface() error {
	m.logger.Info("Bringing WireGuard interface down", "interface", m.interfaceName)

	cmd := exec.Command("wg-quick", "down", m.interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("wg-quick down failed: %w, output: %s", err, string(output))
	}

	m.logger.Info("Interface brought down successfully")
	return nil
}

// GetInterfaceStatus gets the current status of the interface
func (m *Manager) GetInterfaceStatus() (*InterfaceStatus, error) {
	// Check if interface exists
	status := &InterfaceStatus{
		Name:  m.interfaceName,
		State: "DOWN",
		Peers: []PeerStatus{},
	}

	// Check interface state
	cmd := exec.Command("ip", "link", "show", m.interfaceName)
	if err := cmd.Run(); err != nil {
		// Interface doesn't exist or is down
		return status, nil
	}

	// Check if interface is up
	cmd = exec.Command("ip", "link", "show", m.interfaceName)
	output, err := cmd.CombinedOutput()
	if err == nil && strings.Contains(string(output), "state UP") {
		status.State = "UP"
	}

	// Get WireGuard status
	cmd = exec.Command("wg", "show", m.interfaceName, "dump")
	output, err = cmd.CombinedOutput()
	if err != nil {
		// Interface might not have any peers or might be down
		return status, nil
	}

	parsed := m.parseWgShowDump(string(output))
	status.PublicKey = parsed.PublicKey
	status.Peers = parsed.Peers

	return status, nil
}

// parseWgShowDump parses the output of "wg show <iface> dump".
func (m *Manager) parseWgShowDump(output string) *InterfaceStatus {
	status := &InterfaceStatus{
		Name:  m.interfaceName,
		Peers: []PeerStatus{},
	}

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) == 0 || lines[0] == "" {
		return status
	}

	parts := strings.Fields(lines[0])
	if len(parts) > 0 {
		status.PublicKey = parts[0]
	}

	for i := 1; i < len(lines); i++ {
		peer := m.parsePeerLine(lines[i])
		if peer != nil {
			status.Peers = append(status.Peers, *peer)
		}
	}

	return status
}

func (m *Manager) parsePeerLine(line string) *PeerStatus {
	parts := strings.Fields(line)
	if len(parts) < 4 {
		return nil
	}

	peer := &PeerStatus{
		PublicKey: parts[0],
	}

	// Parse allowed IPs
	if len(parts) > 3 {
		allowedIPsStr := parts[3]
		if allowedIPsStr != "(none)" {
			peer.AllowedIPs = strings.Split(allowedIPsStr, ",")
		}
	}

	// Parse endpoint
	if len(parts) > 2 && parts[2] != "(none)" {
		peer.Endpoint = parts[2]
	}

	// Parse latest handshake
	if len(parts) > 4 && parts[4] != "0" {
		var handshake int64
		if _, err := fmt.Sscanf(parts[4], "%d", &handshake); err == nil {
			peer.LatestHandshake = &handshake
		}
	}

	// Parse transfer
	if len(parts) > 5 {
		var rx, tx int64
		if _, err := fmt.Sscanf(parts[5], "%d", &rx); err == nil {
			peer.TransferRx = rx
		}
		if len(parts) > 6 {
			if _, err := fmt.Sscanf(parts[6], "%d", &tx); err == nil {
				peer.TransferTx = tx
			}
		}
	}

	// Parse persistent keepalive
	if len(parts) > 7 && parts[7] != "off" {
		var keepalive int
		if _, err := fmt.Sscanf(parts[7], "%d", &keepalive); err == nil {
			peer.PersistentKeepalive = &keepalive
		}
	}

	return peer
}

// CreateBackup creates a backup of the current configuration
func (m *Manager) CreateBackup() (string, error) {
	backupDir := filepath.Join(m.configDir, "backups")
	if err := os.MkdirAll(backupDir, 0750); err != nil {
		return "", fmt.Errorf("failed to create backup directory: %w", err)
	}

	configPath := fmt.Sprintf("/etc/wireguard/%s.conf", m.interfaceName)
	backupPath := filepath.Join(backupDir, fmt.Sprintf("%s.conf-%s", m.interfaceName, time.Now().Format("20060102-150405")))

	// Read current config
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			// No existing config, that's okay
			return "", nil
		}
		return "", fmt.Errorf("failed to read config for backup: %w", err)
	}

	// Write backup
	if err := os.WriteFile(backupPath, data, 0600); err != nil {
		return "", fmt.Errorf("failed to write backup: %w", err)
	}

	m.logger.Info("Backup created", "backup", backupPath)
	return backupPath, nil
}

