package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"wg-admin/internal/storage"
	"wg-admin/internal/validation"
)

func validateAWGBase(base string) error {
	found := false
	keys := map[string]bool{}
	for _, raw := range strings.Split(base, "\n") {
		line := configLine(raw)
		if line == "" {
			continue
		}
		if line == "[Interface]" && !found {
			found = true
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !found || strings.HasPrefix(line, "[") || !ok || strings.TrimSpace(value) == "" {
			return fmt.Errorf("expected only a populated [Interface] in AWG base")
		}
		keys[strings.ToLower(strings.TrimSpace(key))] = true
	}
	for _, key := range []string{"privatekey", "headerprotectionkey", "address", "listenport"} {
		if !keys[key] {
			return fmt.Errorf("missing %s in AWG base", key)
		}
	}
	return nil
}

func configLine(raw string) string {
	line, _, _ := strings.Cut(raw, "#")
	return strings.TrimSpace(line)
}

type peerSet map[string]*storage.Peer

func (peers peerSet) add(peer *storage.Peer) error {
	if validation.ValidatePublicKey(peer.PublicKey) != nil || validation.ValidateAllowedIPs(peer.AllowedIPs) != nil || validation.ValidateEndpoint(peer.Endpoint) != nil || validation.ValidatePersistentKeepalive(peer.PersistentKeepalive) != nil {
		return fmt.Errorf("invalid AWG peer record")
	}
	if peers[peer.PublicKey] != nil {
		return fmt.Errorf("duplicate AWG peer")
	}
	sort.Strings(peer.AllowedIPs)
	peers[peer.PublicKey] = peer
	return nil
}

func parseAWGPeers(data string) (peerSet, error) {
	peers := peerSet{}
	var peer *storage.Peer
	seenInterface := false
	var fields map[string]bool
	for _, raw := range strings.Split(data, "\n") {
		line := configLine(raw)
		switch {
		case line == "":
			continue
		case line == "[Interface]" && !seenInterface:
			seenInterface = true
			continue
		case !seenInterface:
			return nil, fmt.Errorf("AWG file missing interface header")
		case line == "[Peer]":
			if peer != nil {
				if err := peers.add(peer); err != nil {
					return nil, err
				}
			}
			peer, fields = &storage.Peer{}, map[string]bool{}
			continue
		case strings.HasPrefix(line, "["):
			return nil, fmt.Errorf("unsupported AWG config section")
		case peer == nil:
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		if !ok || fields[key] {
			return nil, fmt.Errorf("malformed or repeated AWG peer field")
		}
		fields[key] = true
		switch key {
		case "publickey":
			peer.PublicKey = value
		case "allowedips":
			for _, ip := range strings.Split(value, ",") {
				peer.AllowedIPs = append(peer.AllowedIPs, strings.TrimSpace(ip))
			}
		case "endpoint":
			peer.Endpoint = value
		case "persistentkeepalive":
			keepalive, err := strconv.Atoi(value)
			if err != nil {
				return nil, fmt.Errorf("invalid keepalive")
			}
			peer.PersistentKeepalive = &keepalive
		default:
			return nil, fmt.Errorf("unsupported AWG peer field; refusing lossy conversion")
		}
	}
	if !seenInterface {
		return nil, fmt.Errorf("no AWG interface section")
	}
	if peer != nil {
		if err := peers.add(peer); err != nil {
			return nil, err
		}
	}
	return peers, nil
}

func (m *Manager) storedAWGPeers() (peerSet, error) {
	records, err := m.peerStorage.ListAllStrict()
	if err != nil {
		return nil, err
	}
	peers := peerSet{}
	var ips []string
	for _, peer := range records {
		if err := peers.add(peer); err != nil {
			return nil, err
		}
		ips = append(ips, peer.AllowedIPs...)
	}
	return peers, validation.ValidateNoIPOverlap(ips)
}

func samePeer(left, right *storage.Peer) bool {
	return left != nil && right != nil && reflect.DeepEqual(left.AllowedIPs, right.AllowedIPs) && left.Endpoint == right.Endpoint && reflect.DeepEqual(left.PersistentKeepalive, right.PersistentKeepalive)
}

func (m *Manager) RenderAWG() error { m.mu.Lock(); defer m.mu.Unlock(); return m.writeAWG(false) }

func (m *Manager) checkBeforeMutation() error {
	if m.amnezia {
		return m.CheckAWGOwnership()
	}
	return nil
}

func (m *Manager) CheckAWGOwnership() error {
	if _, err := m.readBaseConfig(); err != nil {
		return err
	}
	stored, err := m.storedAWGPeers()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(m.systemConfigDir, m.interfaceName+".conf"))
	if err != nil {
		return err
	}
	disk, err := parseAWGPeers(string(data))
	if err != nil {
		return err
	}
	return checkDiskPeers(disk, stored)
}

func checkDiskPeers(disk, stored peerSet) error {
	for key, peer := range disk {
		if !samePeer(peer, stored[key]) {
			return fmt.Errorf("disk peer missing or different in storage; refusing to overwrite")
		}
	}
	return nil
}

func (m *Manager) writeAWG(live bool) error {
	base, err := m.readBaseConfig()
	if err != nil {
		return err
	}
	stored, err := m.storedAWGPeers()
	if err != nil {
		return err
	}
	final := filepath.Join(m.systemConfigDir, m.interfaceName+".conf")
	old, err := os.ReadFile(final)
	if err != nil && (!os.IsNotExist(err) || live) {
		return fmt.Errorf("cannot read AWG boot config: %w", err)
	}
	disk := peerSet{}
	if err == nil {
		disk, err = parseAWGPeers(string(old))
		if err != nil {
			return err
		}
	}
	if !live {
		if err := checkDiskPeers(disk, stored); err != nil {
			return err
		}
	} else {
		status, err := m.wgManager.GetInterfaceStatus()
		if err != nil {
			return err
		}
		if status.State != "UP" {
			return fmt.Errorf("AWG interface is down")
		}
		for _, peer := range status.Peers {
			prior, intended := disk[peer.PublicKey], stored[peer.PublicKey]
			sort.Strings(peer.AllowedIPs)
			if (prior == nil || !reflect.DeepEqual(prior.AllowedIPs, peer.AllowedIPs)) && (intended == nil || !reflect.DeepEqual(intended.AllowedIPs, peer.AllowedIPs)) {
				return fmt.Errorf("unmanaged live AWG peer; refusing sync")
			}
		}
	}
	keys := make([]string, 0, len(stored))
	for key := range stored {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	sections := []string{base}
	for _, key := range keys {
		sections = append(sections, m.buildPeerSection(stored[key]))
	}
	content := strings.Join(sections, "\n\n") + "\n"
	if !live && content == string(old) {
		return nil
	}
	if content != string(old) {
		if _, err := m.wgManager.CreateBackup(); err != nil {
			return err
		}
	}
	dir, err := os.MkdirTemp(m.systemConfigDir, ".wg-admin-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	candidate := filepath.Join(dir, m.interfaceName+".conf")
	if err := os.WriteFile(candidate, []byte(content), 0600); err != nil {
		return err
	}
	if live {
		if err := m.wgManager.ApplyConfig(candidate); err != nil {
			return err
		}
	}
	if err := os.Rename(candidate, final); err != nil {
		if live {
			return errors.Join(err, m.wgManager.ApplyConfig(final))
		}
		return err
	}
	return nil
}

func (m *Manager) restoreAWGPeers(name string) (string, error) {
	if name == "" {
		names, err := m.wgManager.ListBackups()
		if err != nil {
			return "", err
		}
		if len(names) == 0 {
			return "", fmt.Errorf("backup not found")
		}
		name = names[0]
	}
	path, err := m.wgManager.ResolveBackupPath(name)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	desired, err := parseAWGPeers(string(data))
	if err != nil {
		return "", err
	}
	original, err := m.storedAWGPeers()
	if err != nil {
		return "", err
	}
	for key, peer := range desired {
		if prior := original[key]; prior != nil {
			peer.Description = prior.Description
		}
	}
	if err = m.replacePeers(original, desired); err == nil {
		err = m.writeAWG(true)
	}
	if err != nil {
		return "", errors.Join(err, m.replacePeers(desired, original))
	}
	return name, nil
}

func (m *Manager) replacePeers(from, to peerSet) error {
	for _, peer := range to {
		if err := m.peerStorage.Save(peer); err != nil {
			return err
		}
	}
	for key := range from {
		if to[key] == nil && m.peerStorage.Exists(key) {
			if err := m.peerStorage.Delete(key); err != nil {
				return err
			}
		}
	}
	return nil
}
