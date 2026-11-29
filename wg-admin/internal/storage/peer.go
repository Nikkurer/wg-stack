package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"wg-admin/internal/logger"
)

type Peer struct {
	PublicKey           string   `json:"public_key"`
	AllowedIPs          []string `json:"allowed_ips"`
	PersistentKeepalive *int     `json:"persistent_keepalive,omitempty"`
	Description         string   `json:"description,omitempty"`
	Endpoint            string   `json:"endpoint,omitempty"`
}

type PeerStorage struct {
	peersDir string
	logger   *logger.Logger
}

func NewPeerStorage(peersDir string, logger *logger.Logger) *PeerStorage {
	return &PeerStorage{
		peersDir: peersDir,
		logger:   logger,
	}
}

func peerFilePath(peersDir, publicKey string) string {
	sum := sha256.Sum256([]byte(publicKey))
	return filepath.Join(peersDir, hex.EncodeToString(sum[:])+".json")
}

func legacyPeerFilePath(peersDir, publicKey string) string {
	return filepath.Join(peersDir, publicKey+".json")
}

func (s *PeerStorage) Save(peer *Peer) error {
	filename := peerFilePath(s.peersDir, peer.PublicKey)
	data, err := json.Marshal(peer)
	if err != nil {
		return fmt.Errorf("failed to marshal peer: %w", err)
	}

	if err := os.WriteFile(filename, data, 0600); err != nil {
		return fmt.Errorf("failed to write peer file: %w", err)
	}

	legacyPath := legacyPeerFilePath(s.peersDir, peer.PublicKey)
	if legacyPath != filename {
		_ = os.Remove(legacyPath)
	}

	s.logger.Info("Peer saved", "public_key", peer.PublicKey, "file", filename)
	return nil
}

func (s *PeerStorage) Load(publicKey string) (*Peer, error) {
	filename := peerFilePath(s.peersDir, publicKey)
	data, err := os.ReadFile(filename)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("failed to read peer file: %w", err)
		}

		legacyPath := legacyPeerFilePath(s.peersDir, publicKey)
		data, err = os.ReadFile(legacyPath)
		if err != nil {
			if os.IsNotExist(err) {
				return nil, fmt.Errorf("peer not found: %s", publicKey)
			}
			return nil, fmt.Errorf("failed to read peer file: %w", err)
		}

		if writeErr := os.WriteFile(filename, data, 0600); writeErr == nil {
			_ = os.Remove(legacyPath)
		}
	}

	var peer Peer
	if err := json.Unmarshal(data, &peer); err != nil {
		return nil, fmt.Errorf("failed to unmarshal peer: %w", err)
	}

	return &peer, nil
}

func (s *PeerStorage) Delete(publicKey string) error {
	if !s.Exists(publicKey) {
		return fmt.Errorf("peer not found: %s", publicKey)
	}

	if err := os.Remove(peerFilePath(s.peersDir, publicKey)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete peer file: %w", err)
	}
	if err := os.Remove(legacyPeerFilePath(s.peersDir, publicKey)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete peer file: %w", err)
	}

	s.logger.Info("Peer deleted", "public_key", publicKey)
	return nil
}

func (s *PeerStorage) ListAll() ([]*Peer, error) {
	return s.listAll(false)
}

func (s *PeerStorage) ListAllStrict() ([]*Peer, error) {
	return s.listAll(true)
}

func (s *PeerStorage) listAll(strict bool) ([]*Peer, error) {
	files, err := os.ReadDir(s.peersDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read peers directory: %w", err)
	}

	var peers []*Peer
	for _, file := range files {
		if file.IsDir() || filepath.Ext(file.Name()) != ".json" {
			continue
		}

		data, err := os.ReadFile(filepath.Join(s.peersDir, file.Name()))
		if err != nil {
			if strict {
				return nil, fmt.Errorf("cannot read peer record: %w", err)
			}
			s.logger.Error("Failed to load peer file", "file", file.Name(), "error", err)
			continue
		}

		var peer Peer
		if err := json.Unmarshal(data, &peer); err != nil {
			if strict {
				return nil, fmt.Errorf("invalid peer JSON: %s", file.Name())
			}
			s.logger.Error("Failed to unmarshal peer", "file", file.Name(), "error", err)
			continue
		}
		if peer.PublicKey == "" {
			if strict {
				return nil, fmt.Errorf("missing key in peer record: %s", file.Name())
			}
			s.logger.Error("Peer file missing public_key", "file", file.Name())
			continue
		}

		peers = append(peers, &peer)
	}

	return peers, nil
}

func (s *PeerStorage) Exists(publicKey string) bool {
	if _, err := os.Stat(peerFilePath(s.peersDir, publicKey)); err == nil {
		return true
	}
	_, err := os.Stat(legacyPeerFilePath(s.peersDir, publicKey))
	return err == nil
}
