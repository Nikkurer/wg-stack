package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
	"wg-admin/internal/validation"
	"wg-admin/internal/wg"
)

type Manager struct {
	mu              sync.Mutex
	configDir       string
	systemConfigDir string
	interfaceName   string
	peerStorage     *storage.PeerStorage
	wgManager       wg.WGManagerInterface
	logger          *logger.Logger
}

// PeerPatch describes optional peer field updates. Nil pointer means "leave unchanged".
type PeerPatch struct {
	AllowedIPs          *[]string
	PersistentKeepalive *int
	Description         *string
	Endpoint            *string
}

func NewManager(configDir, interfaceName string, peerStorage *storage.PeerStorage, wgManager wg.WGManagerInterface, logger *logger.Logger) *Manager {
	return NewManagerWithPaths(configDir, "/etc/wireguard", interfaceName, peerStorage, wgManager, logger)
}

func NewManagerWithPaths(configDir, systemConfigDir, interfaceName string, peerStorage *storage.PeerStorage, wgManager wg.WGManagerInterface, logger *logger.Logger) *Manager {
	if systemConfigDir == "" {
		systemConfigDir = "/etc/wireguard"
	}
	return &Manager{
		configDir:       configDir,
		systemConfigDir: systemConfigDir,
		interfaceName:   interfaceName,
		peerStorage:     peerStorage,
		wgManager:       wgManager,
		logger:          logger,
	}
}

// GenerateConfig generates WireGuard configuration from stored peers
func (m *Manager) GenerateConfig() (string, error) {
	peers, err := m.peerStorage.ListAll()
	if err != nil {
		return "", fmt.Errorf("failed to list peers: %w", err)
	}

	baseConfig, err := m.readBaseConfig()
	if err != nil {
		return "", fmt.Errorf("failed to read base config: %w", err)
	}

	var peerSections []string
	for _, peer := range peers {
		peerSection := m.buildPeerSection(peer)
		peerSections = append(peerSections, peerSection)
	}

	fullConfig := baseConfig
	if len(peerSections) > 0 {
		fullConfig += "\n\n" + strings.Join(peerSections, "\n\n")
	}

	tempConfigPath := filepath.Join(m.configDir, "interfaces", fmt.Sprintf("%s.conf.tmp", m.interfaceName))
	if err := os.WriteFile(tempConfigPath, []byte(fullConfig), 0600); err != nil {
		return "", fmt.Errorf("failed to write temp config: %w", err)
	}

	return tempConfigPath, nil
}

// ApplyConfig generates and applies the configuration
func (m *Manager) ApplyConfig() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applyConfigLocked()
}

func (m *Manager) applyConfigLocked() error {
	if _, err := m.wgManager.CreateBackup(); err != nil {
		m.logger.Error("Failed to create backup", "error", err)
	}

	configPath, err := m.GenerateConfig()
	if err != nil {
		return fmt.Errorf("failed to generate config: %w", err)
	}

	if err := m.wgManager.ApplyConfig(configPath); err != nil {
		return fmt.Errorf("failed to apply config: %w", err)
	}

	finalConfigPath := filepath.Join(m.systemConfigDir, m.interfaceName+".conf")
	if err := os.MkdirAll(m.systemConfigDir, 0750); err != nil {
		return fmt.Errorf("failed to create system config directory: %w", err)
	}
	if err := os.Rename(configPath, finalConfigPath); err != nil {
		m.logger.Error("Failed to move config to final location", "error", err)
		return fmt.Errorf("failed to move config to final location: %w", err)
	}

	m.logger.Info("Configuration applied successfully", "interface", m.interfaceName)
	return nil
}

// EnsureBaseConfig creates interfaces/{iface}.base.conf if missing.
func (m *Manager) EnsureBaseConfig() error {
	baseConfigPath := filepath.Join(m.configDir, "interfaces", fmt.Sprintf("%s.base.conf", m.interfaceName))
	if _, err := os.Stat(baseConfigPath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to stat base config: %w", err)
	}

	systemConfigPath := filepath.Join(m.systemConfigDir, m.interfaceName+".conf")
	data, err := os.ReadFile(systemConfigPath)
	if err != nil {
		if os.IsNotExist(err) {
			content := fmt.Sprintf("[Interface]\n# Base configuration for %s\n", m.interfaceName)
			return os.WriteFile(baseConfigPath, []byte(content), 0600)
		}
		return fmt.Errorf("failed to read system config: %w", err)
	}

	baseContent, err := extractInterfaceSection(string(data), m.interfaceName)
	if err != nil {
		return err
	}
	return os.WriteFile(baseConfigPath, []byte(baseContent), 0600)
}

func extractInterfaceSection(data, interfaceName string) (string, error) {
	lines := strings.Split(data, "\n")
	var interfaceLines []string
	inInterfaceSection := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[Interface]") {
			inInterfaceSection = true
			interfaceLines = append(interfaceLines, line)
			continue
		}
		if strings.HasPrefix(trimmed, "[") && trimmed != "[Interface]" {
			break
		}
		if inInterfaceSection {
			interfaceLines = append(interfaceLines, line)
		}
	}

	if len(interfaceLines) == 0 {
		return fmt.Sprintf("[Interface]\n# Base configuration for %s\n", interfaceName), nil
	}

	return strings.Join(interfaceLines, "\n"), nil
}

func (m *Manager) readBaseConfig() (string, error) {
	baseConfigPath := filepath.Join(m.configDir, "interfaces", fmt.Sprintf("%s.base.conf", m.interfaceName))

	data, err := os.ReadFile(baseConfigPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Sprintf("[Interface]\n# Base configuration for %s\n", m.interfaceName), nil
		}
		return "", fmt.Errorf("failed to read base config: %w", err)
	}

	return extractInterfaceSection(string(data), m.interfaceName)
}

func (m *Manager) buildPeerSection(peer *storage.Peer) string {
	var lines []string
	lines = append(lines, "[Peer]")
	lines = append(lines, fmt.Sprintf("PublicKey = %s", peer.PublicKey))

	if len(peer.AllowedIPs) > 0 {
		lines = append(lines, fmt.Sprintf("AllowedIPs = %s", strings.Join(peer.AllowedIPs, ", ")))
	}

	if peer.PersistentKeepalive != nil {
		lines = append(lines, fmt.Sprintf("PersistentKeepalive = %d", *peer.PersistentKeepalive))
	}

	if peer.Endpoint != "" {
		lines = append(lines, fmt.Sprintf("Endpoint = %s", peer.Endpoint))
	}

	return strings.Join(lines, "\n")
}

func (m *Manager) validateAllowedIPsForPeer(allowedIPs []string, excludeKey string) error {
	if err := validation.ValidateNoIPOverlap(allowedIPs); err != nil {
		return err
	}

	peers, err := m.peerStorage.ListAll()
	if err != nil {
		return fmt.Errorf("failed to list peers: %w", err)
	}

	for _, peer := range peers {
		if peer.PublicKey == excludeKey {
			continue
		}
		for _, newIP := range allowedIPs {
			for _, existingIP := range peer.AllowedIPs {
				overlap, err := validation.CheckIPOverlap(newIP, existingIP)
				if err != nil {
					return err
				}
				if overlap {
					return fmt.Errorf("allowed_ip %s overlaps with peer %s range %s", newIP, peer.PublicKey, existingIP)
				}
			}
		}
	}

	return nil
}

// AddPeer adds a peer and applies configuration
func (m *Manager) AddPeer(peer *storage.Peer) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.validateAllowedIPsForPeer(peer.AllowedIPs, ""); err != nil {
		return err
	}

	if m.peerStorage.Exists(peer.PublicKey) {
		return fmt.Errorf("peer with public_key %s already exists", peer.PublicKey)
	}

	if err := m.peerStorage.Save(peer); err != nil {
		return fmt.Errorf("failed to save peer: %w", err)
	}

	if err := m.applyConfigLocked(); err != nil {
		if delErr := m.peerStorage.Delete(peer.PublicKey); delErr != nil {
			m.logger.Error("Failed to rollback peer after config error", "error", delErr)
		}
		return fmt.Errorf("failed to apply config: %w", err)
	}

	return nil
}

// RemovePeer removes a peer and applies configuration
func (m *Manager) RemovePeer(publicKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.peerStorage.Exists(publicKey) {
		return fmt.Errorf("peer with public_key %s not found", publicKey)
	}

	peer, err := m.peerStorage.Load(publicKey)
	if err != nil {
		return fmt.Errorf("failed to load peer: %w", err)
	}

	if err := m.peerStorage.Delete(publicKey); err != nil {
		return fmt.Errorf("failed to delete peer: %w", err)
	}

	if err := m.applyConfigLocked(); err != nil {
		if saveErr := m.peerStorage.Save(peer); saveErr != nil {
			m.logger.Error("Failed to rollback peer after config error", "error", saveErr)
		}
		return fmt.Errorf("failed to apply config: %w", err)
	}

	return nil
}

// UpdatePeer updates a peer and applies configuration
func (m *Manager) UpdatePeer(peer *storage.Peer) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.peerStorage.Exists(peer.PublicKey) {
		return fmt.Errorf("peer with public_key %s not found", peer.PublicKey)
	}

	oldPeer, err := m.peerStorage.Load(peer.PublicKey)
	if err != nil {
		return fmt.Errorf("failed to load peer: %w", err)
	}

	if err := m.peerStorage.Save(peer); err != nil {
		return fmt.Errorf("failed to save peer: %w", err)
	}

	if err := m.applyConfigLocked(); err != nil {
		if saveErr := m.peerStorage.Save(oldPeer); saveErr != nil {
			m.logger.Error("Failed to rollback peer after config error", "error", saveErr)
		}
		return fmt.Errorf("failed to apply config: %w", err)
	}

	return nil
}

// UpdatePeerFields merges patch into an existing peer and applies configuration.
func (m *Manager) UpdatePeerFields(publicKey string, patch PeerPatch) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.peerStorage.Exists(publicKey) {
		return fmt.Errorf("peer with public_key %s not found", publicKey)
	}

	oldPeer, err := m.peerStorage.Load(publicKey)
	if err != nil {
		return fmt.Errorf("failed to load peer: %w", err)
	}

	updated := *oldPeer
	if patch.AllowedIPs != nil {
		if err := m.validateAllowedIPsForPeer(*patch.AllowedIPs, publicKey); err != nil {
			return err
		}
		updated.AllowedIPs = *patch.AllowedIPs
	}
	if patch.PersistentKeepalive != nil {
		updated.PersistentKeepalive = patch.PersistentKeepalive
	}
	if patch.Description != nil {
		updated.Description = *patch.Description
	}
	if patch.Endpoint != nil {
		updated.Endpoint = *patch.Endpoint
	}

	if err := m.peerStorage.Save(&updated); err != nil {
		return fmt.Errorf("failed to save peer: %w", err)
	}

	if err := m.applyConfigLocked(); err != nil {
		if saveErr := m.peerStorage.Save(oldPeer); saveErr != nil {
			m.logger.Error("Failed to rollback peer after config error", "error", saveErr)
		}
		return fmt.Errorf("failed to apply config: %w", err)
	}

	return nil
}

// RotatePeer replaces a peer's public key while preserving its settings.
func (m *Manager) RotatePeer(oldPublicKey, newPublicKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if oldPublicKey == newPublicKey {
		return fmt.Errorf("old_public_key and new_public_key must differ")
	}

	if !m.peerStorage.Exists(oldPublicKey) {
		return fmt.Errorf("peer with public_key %s not found", oldPublicKey)
	}

	if m.peerStorage.Exists(newPublicKey) {
		return fmt.Errorf("peer with public_key %s already exists", newPublicKey)
	}

	oldPeer, err := m.peerStorage.Load(oldPublicKey)
	if err != nil {
		return fmt.Errorf("failed to load peer: %w", err)
	}

	if err := m.validateAllowedIPsForPeer(oldPeer.AllowedIPs, oldPublicKey); err != nil {
		return err
	}

	newPeer := &storage.Peer{
		PublicKey:           newPublicKey,
		AllowedIPs:          oldPeer.AllowedIPs,
		PersistentKeepalive: oldPeer.PersistentKeepalive,
		Description:         oldPeer.Description,
		Endpoint:            oldPeer.Endpoint,
	}

	if err := m.peerStorage.Save(newPeer); err != nil {
		return fmt.Errorf("failed to save peer: %w", err)
	}

	if err := m.peerStorage.Delete(oldPublicKey); err != nil {
		if saveErr := m.peerStorage.Save(oldPeer); saveErr != nil {
			m.logger.Error("Failed to rollback after delete error during rotation", "error", saveErr)
		}
		_ = m.peerStorage.Delete(newPublicKey)
		return fmt.Errorf("failed to delete old peer: %w", err)
	}

	if err := m.applyConfigLocked(); err != nil {
		if saveErr := m.peerStorage.Save(oldPeer); saveErr != nil {
			m.logger.Error("Failed to rollback peer after rotation error", "error", saveErr)
		}
		if delErr := m.peerStorage.Delete(newPublicKey); delErr != nil {
			m.logger.Error("Failed to remove new peer after rotation rollback", "error", delErr)
		}
		return fmt.Errorf("failed to apply config: %w", err)
	}

	m.logger.Info("Peer key rotated", "old_public_key", oldPublicKey, "new_public_key", newPublicKey)
	return nil
}

// RestoreConfig restores the system WireGuard config from a backup and applies it via wg syncconf.
// An empty backupName restores the newest backup. Peer JSON files are not modified.
func (m *Manager) RestoreConfig(backupName string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if backupName == "" {
		backups, err := m.wgManager.ListBackups()
		if err != nil {
			return "", err
		}
		if len(backups) == 0 {
			return "", fmt.Errorf("backup not found")
		}
		backupName = backups[0]
	}

	backupPath, err := m.wgManager.ResolveBackupPath(backupName)
	if err != nil {
		return "", err
	}

	if _, err := m.wgManager.CreateBackup(); err != nil {
		m.logger.Error("Failed to create backup before restore", "error", err)
	}

	data, err := os.ReadFile(backupPath)
	if err != nil {
		return "", fmt.Errorf("failed to read backup: %w", err)
	}

	systemConfigPath := filepath.Join(m.systemConfigDir, m.interfaceName+".conf")
	if err := os.MkdirAll(m.systemConfigDir, 0750); err != nil {
		return "", fmt.Errorf("failed to create system config directory: %w", err)
	}
	if err := os.WriteFile(systemConfigPath, data, 0600); err != nil {
		return "", fmt.Errorf("failed to write system config: %w", err)
	}

	if err := m.wgManager.ApplyConfig(systemConfigPath); err != nil {
		return "", fmt.Errorf("failed to apply config: %w", err)
	}

	m.logger.Info("Configuration restored from backup", "backup", backupName)
	return backupName, nil
}
