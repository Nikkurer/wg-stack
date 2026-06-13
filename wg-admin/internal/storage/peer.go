package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"wg-admin/internal/logger"
)

type Peer struct {
	PublicKey         string   `json:"public_key"`
	AllowedIPs       []string `json:"allowed_ips"`
	PersistentKeepalive *int   `json:"persistent_keepalive,omitempty"`
	Description      string   `json:"description,omitempty"`
	Endpoint         string   `json:"endpoint,omitempty"`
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

func (s *PeerStorage) Save(peer *Peer) error {
	filename := filepath.Join(s.peersDir, peer.PublicKey+".json")
	data, err := json.MarshalIndent(peer, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal peer: %w", err)
	}

	if err := os.WriteFile(filename, data, 0644); err != nil {
		return fmt.Errorf("failed to write peer file: %w", err)
	}

	s.logger.Info("Peer saved", "public_key", peer.PublicKey, "file", filename)
	return nil
}

func (s *PeerStorage) Load(publicKey string) (*Peer, error) {
	filename := filepath.Join(s.peersDir, publicKey+".json")
	data, err := os.ReadFile(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("peer not found: %s", publicKey)
		}
		return nil, fmt.Errorf("failed to read peer file: %w", err)
	}

	var peer Peer
	if err := json.Unmarshal(data, &peer); err != nil {
		return nil, fmt.Errorf("failed to unmarshal peer: %w", err)
	}

	return &peer, nil
}

func (s *PeerStorage) Delete(publicKey string) error {
	filename := filepath.Join(s.peersDir, publicKey+".json")
	if err := os.Remove(filename); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("peer not found: %s", publicKey)
		}
		return fmt.Errorf("failed to delete peer file: %w", err)
	}

	s.logger.Info("Peer deleted", "public_key", publicKey)
	return nil
}

func (s *PeerStorage) ListAll() ([]*Peer, error) {
	files, err := os.ReadDir(s.peersDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read peers directory: %w", err)
	}

	var peers []*Peer
	for _, file := range files {
		if file.IsDir() || filepath.Ext(file.Name()) != ".json" {
			continue
		}

		publicKey := file.Name()[:len(file.Name())-5] // Remove .json extension
		peer, err := s.Load(publicKey)
		if err != nil {
			s.logger.Error("Failed to load peer", "public_key", publicKey, "error", err)
			continue
		}
		peers = append(peers, peer)
	}

	return peers, nil
}

func (s *PeerStorage) Exists(publicKey string) bool {
	filename := filepath.Join(s.peersDir, publicKey+".json")
	_, err := os.Stat(filename)
	return err == nil
}

