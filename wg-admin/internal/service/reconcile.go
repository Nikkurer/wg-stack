package service

import (
	"fmt"

	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
	"wg-admin/internal/validation"
	"wg-admin/internal/wg"
)

type ReconcileSource string

const (
	ReconcileSourceStorage ReconcileSource = "storage"
	ReconcileSourceWG      ReconcileSource = "wg"
)

func ParseReconcileSource(value string) (ReconcileSource, error) {
	switch ReconcileSource(value) {
	case ReconcileSourceStorage, ReconcileSourceWG:
		return ReconcileSource(value), nil
	default:
		return "", fmt.Errorf("invalid reconcile source %q (allowed: storage, wg)", value)
	}
}

type ImportFromWGResult struct {
	Imported []string `json:"imported"`
	Updated  []string `json:"updated"`
}

// ImportFromWG imports peers from WireGuard runtime into storage without applying config.
func (s *PeerService) ImportFromWG() (*ImportFromWGResult, error) {
	if _, awg := s.wgManager.(*wg.AmneziaManager); awg {
		return nil, fmt.Errorf("AWG peers are managed in storage; import persistent records offline instead of learned endpoints")
	}
	status, err := s.wgManager.GetInterfaceStatus()
	if err != nil {
		return nil, err
	}
	if status.State != "UP" {
		return nil, fmt.Errorf("interface is down")
	}

	report, err := s.DetectDrift()
	if err != nil {
		return nil, err
	}
	if report.InSync {
		return &ImportFromWGResult{}, nil
	}

	result := &ImportFromWGResult{
		Imported: []string{},
		Updated:  []string{},
	}

	for _, summary := range report.OnlyInWireguard {
		wgPeer, err := s.wgPeerByKey(summary.PublicKey)
		if err != nil {
			return nil, err
		}
		if err := s.saveImportedWGPeer(wgPeer); err != nil {
			return nil, err
		}
		result.Imported = append(result.Imported, summary.PublicKey)
	}

	for _, mismatch := range report.Mismatch {
		wgPeer, err := s.wgPeerByKey(mismatch.PublicKey)
		if err != nil {
			return nil, err
		}
		if err := s.updateStoredPeerFromWG(wgPeer); err != nil {
			return nil, err
		}
		result.Updated = append(result.Updated, mismatch.PublicKey)
	}

	return result, nil
}

func (s *PeerService) wgPeerByKey(publicKey string) (*wg.PeerStatus, error) {
	status, err := s.wgManager.GetInterfaceStatus()
	if err != nil {
		return nil, err
	}
	for i := range status.Peers {
		if status.Peers[i].PublicKey == publicKey {
			return &status.Peers[i], nil
		}
	}
	return nil, fmt.Errorf("peer not found in wireguard: %s", publicKey)
}

func (s *PeerService) saveImportedWGPeer(wgPeer *wg.PeerStatus) error {
	peer, err := peerFromWG(wgPeer)
	if err != nil {
		return err
	}
	return s.peerStorage.Save(peer)
}

func (s *PeerService) updateStoredPeerFromWG(wgPeer *wg.PeerStatus) error {
	storedPeer, err := s.peerStorage.Load(wgPeer.PublicKey)
	if err != nil {
		return err
	}

	if err := validation.ValidateAllowedIPs(wgPeer.AllowedIPs); err != nil {
		return fmt.Errorf("invalid allowed_ips from wireguard: %w", err)
	}

	storedPeer.AllowedIPs = append([]string(nil), wgPeer.AllowedIPs...)
	if wgPeer.Endpoint != "" {
		storedPeer.Endpoint = wgPeer.Endpoint
	}
	if wgPeer.PersistentKeepalive != nil {
		storedPeer.PersistentKeepalive = wgPeer.PersistentKeepalive
	}
	return s.peerStorage.Save(storedPeer)
}

func peerFromWG(wgPeer *wg.PeerStatus) (*storage.Peer, error) {
	if err := validation.ValidatePublicKey(wgPeer.PublicKey); err != nil {
		return nil, fmt.Errorf("invalid public_key from wireguard: %w", err)
	}
	if err := validation.ValidateAllowedIPs(wgPeer.AllowedIPs); err != nil {
		return nil, fmt.Errorf("invalid allowed_ips from wireguard: %w", err)
	}

	peer := &storage.Peer{
		PublicKey:  wgPeer.PublicKey,
		AllowedIPs: append([]string(nil), wgPeer.AllowedIPs...),
	}
	if wgPeer.Endpoint != "" {
		peer.Endpoint = wgPeer.Endpoint
	}
	if wgPeer.PersistentKeepalive != nil {
		peer.PersistentKeepalive = wgPeer.PersistentKeepalive
	}
	return peer, nil
}

// ReconcileOnStartup detects drift and reconciles according to source.
func ReconcileOnStartup(svc *PeerService, log *logger.Logger, source ReconcileSource) {
	report, err := svc.DetectDrift()
	if err != nil {
		log.Error("Startup drift check failed", "error", err)
		return
	}
	if report.InSync {
		log.Info("Startup drift check: in sync")
		return
	}

	logDriftReport(log, report)

	status, err := svc.InterfaceStatus()
	if err != nil {
		log.Error("Startup reconcile skipped", "error", err)
		return
	}
	if status.State != "UP" {
		log.Error("Startup reconcile skipped", "reason", "interface is down", "source", string(source))
		return
	}

	switch source {
	case ReconcileSourceStorage:
		if err := svc.ReloadInterface(); err != nil {
			log.Error("Startup reconcile failed", "source", "storage", "error", err)
			return
		}
		log.Info("Startup reconcile completed", "source", "storage")
	case ReconcileSourceWG:
		result, err := svc.ImportFromWG()
		if err != nil {
			log.Error("Startup reconcile failed", "source", "wg", "error", err)
			return
		}
		log.Info("Startup reconcile completed",
			"source", "wg",
			"imported", len(result.Imported),
			"updated", len(result.Updated))
	}
}

func logDriftReport(log *logger.Logger, report *DriftReport) {
	log.Info("Startup drift detected",
		"only_in_storage", len(report.OnlyInStorage),
		"only_in_wireguard", len(report.OnlyInWireguard),
		"mismatch", len(report.Mismatch))
}
