package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
	"wg-admin/internal/wg"
)

type Manager struct {
	configDir    string
	interfaceName string
	peerStorage  *storage.PeerStorage
	wgManager    wg.WGManagerInterface
	logger       *logger.Logger
}

func NewManager(configDir, interfaceName string, peerStorage *storage.PeerStorage, wgManager wg.WGManagerInterface, logger *logger.Logger) *Manager {
	return &Manager{
		configDir:     configDir,
		interfaceName: interfaceName,
		peerStorage:   peerStorage,
		wgManager:     wgManager,
		logger:        logger,
	}
}

// GenerateConfig generates WireGuard configuration from stored peers
func (m *Manager) GenerateConfig() (string, error) {
	peers, err := m.peerStorage.ListAll()
	if err != nil {
		return "", fmt.Errorf("failed to list peers: %w", err)
	}

	// Read base interface configuration
	baseConfig, err := m.readBaseConfig()
	if err != nil {
		return "", fmt.Errorf("failed to read base config: %w", err)
	}

	// Build peer sections
	var peerSections []string
	for _, peer := range peers {
		peerSection := m.buildPeerSection(peer)
		peerSections = append(peerSections, peerSection)
	}

	// Combine base config and peer sections
	fullConfig := baseConfig
	if len(peerSections) > 0 {
		fullConfig += "\n\n" + strings.Join(peerSections, "\n\n")
	}

	// Write to temporary file
	tempConfigPath := filepath.Join(m.configDir, "interfaces", fmt.Sprintf("%s.conf.tmp", m.interfaceName))
	if err := os.WriteFile(tempConfigPath, []byte(fullConfig), 0600); err != nil {
		return "", fmt.Errorf("failed to write temp config: %w", err)
	}

	return tempConfigPath, nil
}

// ApplyConfig generates and applies the configuration
func (m *Manager) ApplyConfig() error {
	// Create backup before applying
	if _, err := m.wgManager.CreateBackup(); err != nil {
		m.logger.Error("Failed to create backup", "error", err)
		// Continue anyway, backup is not critical
	}

	// Generate configuration
	configPath, err := m.GenerateConfig()
	if err != nil {
		return fmt.Errorf("failed to generate config: %w", err)
	}

	// Apply using wg syncconf
	if err := m.wgManager.ApplyConfig(configPath); err != nil {
		return fmt.Errorf("failed to apply config: %w", err)
	}

	// Move temp config to final location
	finalConfigPath := fmt.Sprintf("/etc/wireguard/%s.conf", m.interfaceName)
	if err := os.Rename(configPath, finalConfigPath); err != nil {
		m.logger.Error("Failed to move config to final location", "error", err)
		// Not critical, config is already applied
	}

	m.logger.Info("Configuration applied successfully", "interface", m.interfaceName)
	return nil
}

func (m *Manager) readBaseConfig() (string, error) {
	// Try to read existing base config
	baseConfigPath := filepath.Join(m.configDir, "interfaces", fmt.Sprintf("%s.base.conf", m.interfaceName))
	
	data, err := os.ReadFile(baseConfigPath)
	if err != nil {
		if os.IsNotExist(err) {
			// Try to read from /etc/wireguard
			systemConfigPath := fmt.Sprintf("/etc/wireguard/%s.conf", m.interfaceName)
			data, err = os.ReadFile(systemConfigPath)
			if err != nil {
				// No base config exists, return minimal config
				return fmt.Sprintf("[Interface]\n# Base configuration for %s\n", m.interfaceName), nil
			}
		} else {
			return "", fmt.Errorf("failed to read base config: %w", err)
		}
	}

	// Extract only [Interface] section
	lines := strings.Split(string(data), "\n")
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
			// Start of another section, stop
			break
		}
		if inInterfaceSection {
			interfaceLines = append(interfaceLines, line)
		}
	}

	if len(interfaceLines) == 0 {
		return fmt.Sprintf("[Interface]\n# Base configuration for %s\n", m.interfaceName), nil
	}

	return strings.Join(interfaceLines, "\n"), nil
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

// AddPeer adds a peer and applies configuration
func (m *Manager) AddPeer(peer *storage.Peer) error {
	if m.peerStorage.Exists(peer.PublicKey) {
		return fmt.Errorf("peer with public_key %s already exists", peer.PublicKey)
	}

	if err := m.peerStorage.Save(peer); err != nil {
		return fmt.Errorf("failed to save peer: %w", err)
	}

	if err := m.ApplyConfig(); err != nil {
		// Rollback: remove peer if config application failed
		if delErr := m.peerStorage.Delete(peer.PublicKey); delErr != nil {
			m.logger.Error("Failed to rollback peer after config error", "error", delErr)
		}
		return fmt.Errorf("failed to apply config: %w", err)
	}

	return nil
}

// RemovePeer removes a peer and applies configuration
func (m *Manager) RemovePeer(publicKey string) error {
	if !m.peerStorage.Exists(publicKey) {
		return fmt.Errorf("peer with public_key %s not found", publicKey)
	}

	// Load peer before deletion for rollback
	peer, err := m.peerStorage.Load(publicKey)
	if err != nil {
		return fmt.Errorf("failed to load peer: %w", err)
	}

	if err := m.peerStorage.Delete(publicKey); err != nil {
		return fmt.Errorf("failed to delete peer: %w", err)
	}

	if err := m.ApplyConfig(); err != nil {
		// Rollback: restore peer if config application failed
		if saveErr := m.peerStorage.Save(peer); saveErr != nil {
			m.logger.Error("Failed to rollback peer after config error", "error", saveErr)
		}
		return fmt.Errorf("failed to apply config: %w", err)
	}

	return nil
}

// UpdatePeer updates a peer and applies configuration
func (m *Manager) UpdatePeer(peer *storage.Peer) error {
	if !m.peerStorage.Exists(peer.PublicKey) {
		return fmt.Errorf("peer with public_key %s not found", peer.PublicKey)
	}

	// Load old peer for rollback
	oldPeer, err := m.peerStorage.Load(peer.PublicKey)
	if err != nil {
		return fmt.Errorf("failed to load peer: %w", err)
	}

	if err := m.peerStorage.Save(peer); err != nil {
		return fmt.Errorf("failed to save peer: %w", err)
	}

	if err := m.ApplyConfig(); err != nil {
		// Rollback: restore old peer if config application failed
		if saveErr := m.peerStorage.Save(oldPeer); saveErr != nil {
			m.logger.Error("Failed to rollback peer after config error", "error", saveErr)
		}
		return fmt.Errorf("failed to apply config: %w", err)
	}

	return nil
}

