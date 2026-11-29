package wg

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"wg-admin/internal/logger"
)

type Manager struct {
	interfaceName   string
	configDir       string
	systemConfigDir string
	maxBackups      int
	logger          *logger.Logger
}

type PeerStatus struct {
	PublicKey           string   `json:"public_key"`
	AllowedIPs          []string `json:"allowed_ips"`
	LatestHandshake     *int64   `json:"latest_handshake,omitempty"`
	TransferRx          int64    `json:"transfer_rx"`
	TransferTx          int64    `json:"transfer_tx"`
	Endpoint            string   `json:"endpoint,omitempty"`
	PersistentKeepalive *int     `json:"persistent_keepalive,omitempty"`
}

type InterfaceStatus struct {
	Name      string       `json:"name"`
	PublicKey string       `json:"public_key"`
	State     string       `json:"state"` // UP or DOWN
	Peers     []PeerStatus `json:"peers"`
}

func NewManager(interfaceName, configDir string, logger *logger.Logger) *Manager {
	return NewManagerWithOptions(interfaceName, configDir, "/etc/wireguard", 20, logger)
}

func NewManagerWithOptions(interfaceName, configDir, systemConfigDir string, maxBackups int, logger *logger.Logger) *Manager {
	if systemConfigDir == "" {
		systemConfigDir = "/etc/wireguard"
	}
	if maxBackups <= 0 {
		maxBackups = 20
	}
	return &Manager{
		interfaceName:   interfaceName,
		configDir:       configDir,
		systemConfigDir: systemConfigDir,
		maxBackups:      maxBackups,
		logger:          logger,
	}
}

func (m *Manager) runCommand(action, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		m.logger.Error(action+" failed", "error", err, "output", string(output))
		return fmt.Errorf("%s failed: %w", action, err)
	}
	return nil
}

// ApplyConfig applies configuration using wg syncconf
func (m *Manager) ApplyConfig(configPath string) error {
	m.logger.Info("Applying WireGuard configuration", "interface", m.interfaceName, "config", configPath)
	if err := m.runCommand("wg syncconf", "wg", "syncconf", m.interfaceName, configPath); err != nil {
		return err
	}
	m.logger.Info("Configuration applied successfully")
	return nil
}

// ReloadInterface reloads the interface using systemctl
func (m *Manager) ReloadInterface() error {
	m.logger.Info("Reloading WireGuard interface", "interface", m.interfaceName)
	if err := m.runCommand("systemctl reload", "systemctl", "reload", fmt.Sprintf("wg-quick@%s", m.interfaceName)); err != nil {
		return err
	}
	m.logger.Info("Interface reloaded successfully")
	return nil
}

// RestartInterface restarts the interface
func (m *Manager) RestartInterface() error {
	m.logger.Info("Restarting WireGuard interface", "interface", m.interfaceName)
	if err := m.runCommand("systemctl restart", "systemctl", "restart", fmt.Sprintf("wg-quick@%s", m.interfaceName)); err != nil {
		return err
	}
	m.logger.Info("Interface restarted successfully")
	return nil
}

// UpInterface brings the interface up
func (m *Manager) UpInterface() error {
	m.logger.Info("Bringing WireGuard interface up", "interface", m.interfaceName)
	if err := m.runCommand("wg-quick up", "wg-quick", "up", m.interfaceName); err != nil {
		return err
	}
	m.logger.Info("Interface brought up successfully")
	return nil
}

// DownInterface brings the interface down
func (m *Manager) DownInterface() error {
	m.logger.Info("Bringing WireGuard interface down", "interface", m.interfaceName)
	if err := m.runCommand("wg-quick down", "wg-quick", "down", m.interfaceName); err != nil {
		return err
	}
	m.logger.Info("Interface brought down successfully")
	return nil
}

// GetInterfaceStatus gets the current status of the interface
func (m *Manager) GetInterfaceStatus() (*InterfaceStatus, error) {
	status := &InterfaceStatus{
		Name:  m.interfaceName,
		State: "DOWN",
		Peers: []PeerStatus{},
	}

	cmd := exec.Command("ip", "link", "show", m.interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return status, nil
	}
	if strings.Contains(string(output), "state UP") || strings.Contains(string(output), "LOWER_UP") {
		status.State = "UP"
	}

	cmd = exec.Command("wg", "show", m.interfaceName, "dump")
	output, err = cmd.CombinedOutput()
	if err != nil {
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
	if len(parts) > 1 {
		status.PublicKey = parts[1]
	} else if len(parts) > 0 {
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

	if len(parts) > 3 {
		allowedIPsStr := parts[3]
		if allowedIPsStr != "(none)" {
			peer.AllowedIPs = strings.Split(allowedIPsStr, ",")
		}
	}

	if len(parts) > 2 && parts[2] != "(none)" {
		peer.Endpoint = parts[2]
	}

	if len(parts) > 4 && parts[4] != "0" {
		var handshake int64
		if _, err := fmt.Sscanf(parts[4], "%d", &handshake); err == nil {
			peer.LatestHandshake = &handshake
		}
	}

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

	configPath := filepath.Join(m.systemConfigDir, m.interfaceName+".conf")
	backupPath := filepath.Join(backupDir, fmt.Sprintf("%s.conf-%s", m.interfaceName, time.Now().Format("20060102-150405.000000000")))

	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("failed to read config for backup: %w", err)
	}

	if err := os.WriteFile(backupPath, data, 0600); err != nil {
		return "", fmt.Errorf("failed to write backup: %w", err)
	}

	if err := m.pruneOldBackups(backupDir); err != nil {
		m.logger.Error("Failed to prune old backups", "error", err)
	}

	m.logger.Info("Backup created", "backup", backupPath)
	return backupPath, nil
}

func (m *Manager) pruneOldBackups(backupDir string) error {
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		return err
	}

	type backupEntry struct {
		name string
	}
	var backups []backupEntry
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		backups = append(backups, backupEntry{name: entry.Name()})
	}

	if len(backups) <= m.maxBackups {
		return nil
	}

	type namedInfo struct {
		name    string
		modTime time.Time
	}
	var infos []namedInfo
	for _, backup := range backups {
		info, err := os.Stat(filepath.Join(backupDir, backup.name))
		if err != nil {
			continue
		}
		infos = append(infos, namedInfo{name: backup.name, modTime: info.ModTime()})
	}

	sort.Slice(infos, func(i, j int) bool {
		return infos[i].modTime.After(infos[j].modTime)
	})

	for _, old := range infos[m.maxBackups:] {
		if err := os.Remove(filepath.Join(backupDir, old.name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	return nil
}

var backupSuffixRE = regexp.MustCompile(`^\d{8}-\d{6}(\.\d{9})?$`)

func (m *Manager) backupDir() string {
	return filepath.Join(m.configDir, "backups")
}

func (m *Manager) validateBackupName(name string) error {
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, `\`) || strings.Contains(name, "..") {
		return fmt.Errorf("invalid backup name")
	}

	prefix := m.interfaceName + ".conf-"
	if !strings.HasPrefix(name, prefix) {
		return fmt.Errorf("invalid backup name")
	}
	if !backupSuffixRE.MatchString(strings.TrimPrefix(name, prefix)) {
		return fmt.Errorf("invalid backup name")
	}
	return nil
}

// ListBackups returns backup filenames for the interface, newest first.
func (m *Manager) ListBackups() ([]string, error) {
	entries, err := os.ReadDir(m.backupDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to list backups: %w", err)
	}

	prefix := m.interfaceName + ".conf-"
	type namedInfo struct {
		name    string
		modTime time.Time
	}
	var infos []namedInfo
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		if err := m.validateBackupName(entry.Name()); err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		infos = append(infos, namedInfo{name: entry.Name(), modTime: info.ModTime()})
	}

	sort.Slice(infos, func(i, j int) bool {
		return infos[i].modTime.After(infos[j].modTime)
	})

	names := make([]string, len(infos))
	for i, info := range infos {
		names[i] = info.name
	}
	return names, nil
}

// ResolveBackupPath validates the backup name and returns its absolute path.
func (m *Manager) ResolveBackupPath(name string) (string, error) {
	if err := m.validateBackupName(name); err != nil {
		return "", err
	}

	backupDir, err := filepath.Abs(m.backupDir())
	if err != nil {
		return "", fmt.Errorf("failed to resolve backup directory: %w", err)
	}
	path, err := filepath.Abs(filepath.Join(backupDir, name))
	if err != nil {
		return "", fmt.Errorf("failed to resolve backup path: %w", err)
	}
	if path != backupDir && !strings.HasPrefix(path, backupDir+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid backup name")
	}

	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("backup not found: %s", name)
		}
		return "", fmt.Errorf("failed to stat backup: %w", err)
	}
	return path, nil
}
