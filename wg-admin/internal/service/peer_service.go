package service

import (
	"fmt"
	"strings"

	"wg-admin/internal/config"
	"wg-admin/internal/ippool"
	"wg-admin/internal/storage"
	"wg-admin/internal/validation"
	"wg-admin/internal/wg"
)

type PeerService struct {
	configManager config.ConfigManagerInterface
	wgManager     wg.WGManagerInterface
	peerStorage   storage.Store
}

func NewPeerService(configManager config.ConfigManagerInterface, wgManager wg.WGManagerInterface, peerStorage storage.Store) *PeerService {
	return &PeerService{
		configManager: configManager,
		wgManager:     wgManager,
		peerStorage:   peerStorage,
	}
}

type AddPeerInput struct {
	PublicKey           string
	AllowedIPs          []string
	PersistentKeepalive *int
	Description         string
	Endpoint            string
}

type UpdatePeerInput struct {
	PublicKey           string
	AllowedIPs          []string
	PersistentKeepalive *int
	Description         *string
	Endpoint            *string
}

type PeerDTO struct {
	PublicKey           string   `json:"public_key"`
	AllowedIPs          []string `json:"allowed_ips"`
	LatestHandshake     *int64   `json:"latest_handshake,omitempty"`
	TransferRx          int64    `json:"transfer_rx"`
	TransferTx          int64    `json:"transfer_tx"`
	Endpoint            string   `json:"endpoint,omitempty"`
	PersistentKeepalive *int     `json:"persistent_keepalive,omitempty"`
	Description         string   `json:"description,omitempty"`
}

func (s *PeerService) AddPeer(input AddPeerInput) error {
	if err := validation.ValidatePublicKey(input.PublicKey); err != nil {
		return fmt.Errorf("invalid public_key: %w", err)
	}
	if len(input.AllowedIPs) > 0 {
		if err := validation.ValidateAllowedIPs(input.AllowedIPs); err != nil {
			return fmt.Errorf("invalid allowed_ips: %w", err)
		}
	}
	if input.Endpoint != "" {
		if err := validation.ValidateEndpoint(input.Endpoint); err != nil {
			return fmt.Errorf("invalid endpoint: %w", err)
		}
	}
	if err := validation.ValidatePersistentKeepalive(input.PersistentKeepalive); err != nil {
		return fmt.Errorf("invalid persistent_keepalive: %w", err)
	}

	peer := &storage.Peer{
		PublicKey:           input.PublicKey,
		AllowedIPs:          input.AllowedIPs,
		PersistentKeepalive: input.PersistentKeepalive,
		Description:         input.Description,
		Endpoint:            input.Endpoint,
	}
	return s.configManager.AddPeer(peer)
}

func (s *PeerService) RemovePeer(publicKey string) error {
	if err := validation.ValidatePublicKey(publicKey); err != nil {
		return fmt.Errorf("invalid public_key: %w", err)
	}
	return s.configManager.RemovePeer(publicKey)
}

func (s *PeerService) UpdatePeer(input UpdatePeerInput) error {
	if err := validation.ValidatePublicKey(input.PublicKey); err != nil {
		return fmt.Errorf("invalid public_key: %w", err)
	}

	patch := config.PeerPatch{}
	if input.AllowedIPs != nil {
		if err := validation.ValidateAllowedIPs(input.AllowedIPs); err != nil {
			return fmt.Errorf("invalid allowed_ips: %w", err)
		}
		patch.AllowedIPs = &input.AllowedIPs
	}
	if input.PersistentKeepalive != nil {
		if err := validation.ValidatePersistentKeepalive(input.PersistentKeepalive); err != nil {
			return fmt.Errorf("invalid persistent_keepalive: %w", err)
		}
		patch.PersistentKeepalive = input.PersistentKeepalive
	}
	if input.Description != nil {
		patch.Description = input.Description
	}
	if input.Endpoint != nil {
		if err := validation.ValidateEndpoint(*input.Endpoint); err != nil {
			return fmt.Errorf("invalid endpoint: %w", err)
		}
		patch.Endpoint = input.Endpoint
	}

	return s.configManager.UpdatePeerFields(input.PublicKey, patch)
}

type RotatePeerInput struct {
	OldPublicKey string
	NewPublicKey string
}

func (s *PeerService) RotatePeer(input RotatePeerInput) error {
	if err := validation.ValidatePublicKey(input.OldPublicKey); err != nil {
		return fmt.Errorf("invalid old_public_key: %w", err)
	}
	if err := validation.ValidatePublicKey(input.NewPublicKey); err != nil {
		return fmt.Errorf("invalid new_public_key: %w", err)
	}
	if input.OldPublicKey == input.NewPublicKey {
		return fmt.Errorf("invalid new_public_key: old_public_key and new_public_key must differ")
	}
	return s.configManager.RotatePeer(input.OldPublicKey, input.NewPublicKey)
}

func (s *PeerService) RestoreConfig(backupName string) (string, error) {
	return s.configManager.RestoreConfig(backupName)
}

func (s *PeerService) ListAllocatedIPs() (*ippool.AllocatedReport, error) {
	return s.configManager.ListAllocatedIPs()
}

func (s *PeerService) ListPeers() ([]PeerDTO, error) {
	storedPeers, err := s.peerStorage.ListAll()
	if err != nil {
		return nil, err
	}

	status, err := s.wgManager.GetInterfaceStatus()
	if err != nil {
		status = nil
	}

	statusMap := make(map[string]*wg.PeerStatus)
	if status != nil {
		for i := range status.Peers {
			statusMap[status.Peers[i].PublicKey] = &status.Peers[i]
		}
	}

	peers := make([]PeerDTO, 0, len(storedPeers))
	for _, storedPeer := range storedPeers {
		dto := PeerDTO{
			PublicKey:           storedPeer.PublicKey,
			AllowedIPs:          storedPeer.AllowedIPs,
			PersistentKeepalive: storedPeer.PersistentKeepalive,
			Description:         storedPeer.Description,
			Endpoint:            storedPeer.Endpoint,
		}
		if st, ok := statusMap[storedPeer.PublicKey]; ok {
			dto.LatestHandshake = st.LatestHandshake
			dto.TransferRx = st.TransferRx
			dto.TransferTx = st.TransferTx
			if st.Endpoint != "" {
				dto.Endpoint = st.Endpoint
			}
			if st.PersistentKeepalive != nil {
				dto.PersistentKeepalive = st.PersistentKeepalive
			}
		}
		peers = append(peers, dto)
	}

	return peers, nil
}

func (s *PeerService) InterfaceStatus() (*wg.InterfaceStatus, error) {
	return s.wgManager.GetInterfaceStatus()
}

func (s *PeerService) ReloadInterface() error {
	return s.configManager.ApplyConfig()
}

func (s *PeerService) RestartInterface() error {
	return s.wgManager.RestartInterface()
}

func (s *PeerService) UpInterface() error {
	return s.wgManager.UpInterface()
}

func (s *PeerService) DownInterface() error {
	return s.wgManager.DownInterface()
}

func IsNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "not found")
}

func IsAlreadyExists(err error) bool {
	return err != nil && strings.Contains(err.Error(), "already exists")
}
