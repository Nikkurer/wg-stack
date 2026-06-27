package service

import (
	"testing"

	"wg-admin/internal/config"
	"wg-admin/internal/ippool"
	"wg-admin/internal/storage"
	"wg-admin/internal/wg"
)

type driftStore struct {
	peers []*storage.Peer
}

func (s *driftStore) Save(*storage.Peer) error             { return nil }
func (s *driftStore) Load(string) (*storage.Peer, error)   { return nil, nil }
func (s *driftStore) Delete(string) error                  { return nil }
func (s *driftStore) Exists(string) bool                   { return false }
func (s *driftStore) ListAll() ([]*storage.Peer, error)  { return s.peers, nil }

type driftWGManager struct {
	status *wg.InterfaceStatus
	err    error
}

func (m *driftWGManager) ApplyConfig(string) error                    { return nil }
func (m *driftWGManager) ReloadInterface() error                      { return nil }
func (m *driftWGManager) RestartInterface() error                    { return nil }
func (m *driftWGManager) UpInterface() error                          { return nil }
func (m *driftWGManager) DownInterface() error                        { return nil }
func (m *driftWGManager) GetInterfaceStatus() (*wg.InterfaceStatus, error) {
	return m.status, m.err
}
func (m *driftWGManager) CreateBackup() (string, error)               { return "", nil }
func (m *driftWGManager) ListBackups() ([]string, error)              { return nil, nil }
func (m *driftWGManager) ResolveBackupPath(string) (string, error)    { return "", nil }

type noopConfigManager struct{}

func (noopConfigManager) AddPeer(*storage.Peer) error                      { return nil }
func (noopConfigManager) RemovePeer(string) error                          { return nil }
func (noopConfigManager) UpdatePeer(*storage.Peer) error                  { return nil }
func (noopConfigManager) UpdatePeerFields(string, config.PeerPatch) error { return nil }
func (noopConfigManager) RotatePeer(string, string) error                  { return nil }
func (noopConfigManager) RestoreConfig(string) (string, error)             { return "", nil }
func (noopConfigManager) GenerateConfig() (string, error)                  { return "", nil }
func (noopConfigManager) ApplyConfig() error                               { return nil }
func (noopConfigManager) ListAllocatedIPs() (*ippool.AllocatedReport, error) {
	return &ippool.AllocatedReport{}, nil
}

func TestPeerService_DetectDrift_InSync(t *testing.T) {
	svc := NewPeerService(
		noopConfigManager{},
		&driftWGManager{status: &wg.InterfaceStatus{
			Peers: []wg.PeerStatus{{PublicKey: "key1", AllowedIPs: []string{"10.8.0.2/32", "10.8.0.3/32"}}},
		}},
		&driftStore{peers: []*storage.Peer{{PublicKey: "key1", AllowedIPs: []string{"10.8.0.3/32", "10.8.0.2/32"}}}},
	)

	report, err := svc.DetectDrift()
	if err != nil {
		t.Fatalf("DetectDrift() error = %v", err)
	}
	if !report.InSync {
		t.Fatalf("InSync = false, want true: %+v", report)
	}
}

func TestPeerService_DetectDrift_OnlyInStorage(t *testing.T) {
	svc := NewPeerService(
		noopConfigManager{},
		&driftWGManager{status: &wg.InterfaceStatus{}},
		&driftStore{peers: []*storage.Peer{{PublicKey: "key1", AllowedIPs: []string{"10.8.0.2/32"}}}},
	)

	report, err := svc.DetectDrift()
	if err != nil {
		t.Fatalf("DetectDrift() error = %v", err)
	}
	if report.InSync || len(report.OnlyInStorage) != 1 {
		t.Fatalf("report = %+v, want one only_in_storage entry", report)
	}
}

func TestPeerService_DetectDrift_OnlyInWireguard(t *testing.T) {
	svc := NewPeerService(
		noopConfigManager{},
		&driftWGManager{status: &wg.InterfaceStatus{
			Peers: []wg.PeerStatus{{PublicKey: "key1", AllowedIPs: []string{"10.8.0.2/32"}}},
		}},
		&driftStore{},
	)

	report, err := svc.DetectDrift()
	if err != nil {
		t.Fatalf("DetectDrift() error = %v", err)
	}
	if report.InSync || len(report.OnlyInWireguard) != 1 {
		t.Fatalf("report = %+v, want one only_in_wireguard entry", report)
	}
}

func TestPeerService_DetectDrift_Mismatch(t *testing.T) {
	svc := NewPeerService(
		noopConfigManager{},
		&driftWGManager{status: &wg.InterfaceStatus{
			Peers: []wg.PeerStatus{{PublicKey: "key1", AllowedIPs: []string{"10.8.0.3/32"}}},
		}},
		&driftStore{peers: []*storage.Peer{{PublicKey: "key1", AllowedIPs: []string{"10.8.0.2/32"}}}},
	)

	report, err := svc.DetectDrift()
	if err != nil {
		t.Fatalf("DetectDrift() error = %v", err)
	}
	if report.InSync || len(report.Mismatch) != 1 {
		t.Fatalf("report = %+v, want one mismatch entry", report)
	}
}
