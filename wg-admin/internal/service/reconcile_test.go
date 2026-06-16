package service

import (
	"encoding/base64"
	"fmt"
	"testing"

	"wg-admin/internal/storage"
	"wg-admin/internal/wg"
)

func TestParseReconcileSource(t *testing.T) {
	tests := []struct {
		input   string
		want    ReconcileSource
		wantErr bool
	}{
		{"storage", ReconcileSourceStorage, false},
		{"wg", ReconcileSourceWG, false},
		{"both", "", true},
		{"", "", true},
	}

	for _, tt := range tests {
		got, err := ParseReconcileSource(tt.input)
		if tt.wantErr {
			if err == nil {
				t.Errorf("ParseReconcileSource(%q) error = nil, want error", tt.input)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseReconcileSource(%q) error = %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseReconcileSource(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestPeerService_ImportFromWG(t *testing.T) {
	wgOnlyKey := testPublicKey(1)
	bothKey := testPublicKey(2)

	store := &importStore{peers: map[string]*storage.Peer{}}
	wgManager := &importWGManager{
		status: &wg.InterfaceStatus{
			State: "UP",
			Peers: []wg.PeerStatus{
				{PublicKey: wgOnlyKey, AllowedIPs: []string{"10.8.0.5/32"}},
				{PublicKey: bothKey, AllowedIPs: []string{"10.8.0.2/32", "10.8.0.3/32"}},
			},
		},
	}
	svc := NewPeerService(noopConfigManager{}, wgManager, store)

	store.peers[bothKey] = &storage.Peer{
		PublicKey:  bothKey,
		AllowedIPs: []string{"10.8.0.2/32"},
	}

	result, err := svc.ImportFromWG()
	if err != nil {
		t.Fatalf("ImportFromWG() error = %v", err)
	}
	if len(result.Imported) != 1 || result.Imported[0] != wgOnlyKey {
		t.Errorf("Imported = %v, want [%s]", result.Imported, wgOnlyKey)
	}
	if len(result.Updated) != 1 || result.Updated[0] != bothKey {
		t.Errorf("Updated = %v, want [%s]", result.Updated, bothKey)
	}
	if store.peers[wgOnlyKey] == nil {
		t.Fatal("expected wg-only peer in storage")
	}
	if len(store.peers[bothKey].AllowedIPs) != 2 {
		t.Errorf("bothKey allowed_ips = %v, want 2 entries", store.peers[bothKey].AllowedIPs)
	}
}

func testPublicKey(seed byte) string {
	key := make([]byte, 32)
	for i := range key {
		key[i] = seed + byte(i)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func TestPeerService_ImportFromWG_InterfaceDown(t *testing.T) {
	svc := NewPeerService(
		noopConfigManager{},
		&importWGManager{status: &wg.InterfaceStatus{State: "DOWN"}},
		&importStore{peers: map[string]*storage.Peer{}},
	)

	if _, err := svc.ImportFromWG(); err == nil {
		t.Fatal("ImportFromWG() expected error when interface is down")
	}
}

type importStore struct {
	peers map[string]*storage.Peer
}

func (s *importStore) Save(peer *storage.Peer) error {
	s.peers[peer.PublicKey] = peer
	return nil
}

func (s *importStore) Load(publicKey string) (*storage.Peer, error) {
	peer, ok := s.peers[publicKey]
	if !ok {
		return nil, fmt.Errorf("peer not found: %s", publicKey)
	}
	copy := *peer
	if peer.AllowedIPs != nil {
		copy.AllowedIPs = append([]string(nil), peer.AllowedIPs...)
	}
	return &copy, nil
}

func (s *importStore) Delete(string) error { return nil }

func (s *importStore) Exists(publicKey string) bool {
	_, ok := s.peers[publicKey]
	return ok
}

func (s *importStore) ListAll() ([]*storage.Peer, error) {
	peers := make([]*storage.Peer, 0, len(s.peers))
	for _, peer := range s.peers {
		copy := *peer
		if peer.AllowedIPs != nil {
			copy.AllowedIPs = append([]string(nil), peer.AllowedIPs...)
		}
		peers = append(peers, &copy)
	}
	return peers, nil
}

type importWGManager struct {
	status *wg.InterfaceStatus
}

func (m *importWGManager) ApplyConfig(string) error                 { return nil }
func (m *importWGManager) ReloadInterface() error                   { return nil }
func (m *importWGManager) RestartInterface() error                  { return nil }
func (m *importWGManager) UpInterface() error                       { return nil }
func (m *importWGManager) DownInterface() error                     { return nil }
func (m *importWGManager) GetInterfaceStatus() (*wg.InterfaceStatus, error) {
	return m.status, nil
}
func (m *importWGManager) CreateBackup() (string, error)            { return "", nil }
func (m *importWGManager) ListBackups() ([]string, error)           { return nil, nil }
func (m *importWGManager) ResolveBackupPath(string) (string, error) { return "", nil }
