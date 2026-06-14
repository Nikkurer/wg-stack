package service

import (
	"sort"

	"wg-admin/internal/storage"
	"wg-admin/internal/wg"
)

type DriftPeerSummary struct {
	PublicKey  string   `json:"public_key"`
	AllowedIPs []string `json:"allowed_ips"`
}

type DriftMismatch struct {
	PublicKey string           `json:"public_key"`
	Storage   DriftPeerSummary `json:"storage"`
	Wireguard DriftPeerSummary `json:"wireguard"`
}

type DriftReport struct {
	InSync          bool               `json:"in_sync"`
	OnlyInStorage   []DriftPeerSummary `json:"only_in_storage"`
	OnlyInWireguard []DriftPeerSummary `json:"only_in_wireguard"`
	Mismatch        []DriftMismatch    `json:"mismatch"`
}

func (s *PeerService) DetectDrift() (*DriftReport, error) {
	storedPeers, err := s.peerStorage.ListAll()
	if err != nil {
		return nil, err
	}

	status, err := s.wgManager.GetInterfaceStatus()
	if err != nil {
		return nil, err
	}

	storageMap := make(map[string]*storage.Peer, len(storedPeers))
	for _, peer := range storedPeers {
		storageMap[peer.PublicKey] = peer
	}

	wgMap := make(map[string]*wg.PeerStatus)
	if status != nil {
		for i := range status.Peers {
			wgMap[status.Peers[i].PublicKey] = &status.Peers[i]
		}
	}

	report := &DriftReport{
		OnlyInStorage:   []DriftPeerSummary{},
		OnlyInWireguard: []DriftPeerSummary{},
		Mismatch:        []DriftMismatch{},
	}

	for publicKey, storedPeer := range storageMap {
		wgPeer, ok := wgMap[publicKey]
		if !ok {
			report.OnlyInStorage = append(report.OnlyInStorage, driftSummary(storedPeer.PublicKey, storedPeer.AllowedIPs))
			continue
		}
		if !allowedIPsEqual(storedPeer.AllowedIPs, wgPeer.AllowedIPs) {
			report.Mismatch = append(report.Mismatch, DriftMismatch{
				PublicKey: publicKey,
				Storage:   driftSummary(storedPeer.PublicKey, storedPeer.AllowedIPs),
				Wireguard: driftSummary(wgPeer.PublicKey, wgPeer.AllowedIPs),
			})
		}
	}

	for publicKey, wgPeer := range wgMap {
		if _, ok := storageMap[publicKey]; ok {
			continue
		}
		report.OnlyInWireguard = append(report.OnlyInWireguard, driftSummary(wgPeer.PublicKey, wgPeer.AllowedIPs))
	}

	report.InSync = len(report.OnlyInStorage) == 0 &&
		len(report.OnlyInWireguard) == 0 &&
		len(report.Mismatch) == 0

	return report, nil
}

func driftSummary(publicKey string, allowedIPs []string) DriftPeerSummary {
	if allowedIPs == nil {
		allowedIPs = []string{}
	}
	return DriftPeerSummary{
		PublicKey:  publicKey,
		AllowedIPs: append([]string(nil), allowedIPs...),
	}
}

func allowedIPsEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	aa := append([]string(nil), a...)
	bb := append([]string(nil), b...)
	sort.Strings(aa)
	sort.Strings(bb)
	for i := range aa {
		if aa[i] != bb[i] {
			return false
		}
	}
	return true
}
