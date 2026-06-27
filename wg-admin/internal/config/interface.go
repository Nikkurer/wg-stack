package config

import (
	"wg-admin/internal/ippool"
	"wg-admin/internal/storage"
)

// ConfigManagerInterface defines the interface for configuration management operations
type ConfigManagerInterface interface {
	AddPeer(peer *storage.Peer) error
	RemovePeer(publicKey string) error
	UpdatePeer(peer *storage.Peer) error
	UpdatePeerFields(publicKey string, patch PeerPatch) error
	RotatePeer(oldPublicKey, newPublicKey string) error
	RestoreConfig(backupName string) (string, error)
	GenerateConfig() (string, error)
	ApplyConfig() error
	ListAllocatedIPs() (*ippool.AllocatedReport, error)
}

