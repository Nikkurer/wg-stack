package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"wg-admin/internal/config"
	"wg-admin/internal/logger"
	"wg-admin/internal/storage"
	"wg-admin/internal/validation"
	"wg-admin/internal/wg"
)

type Handler struct {
	configManager config.ConfigManagerInterface
	wgManager     wg.WGManagerInterface
	peerStorage   *storage.PeerStorage
	logger        *logger.Logger
}

func NewHandler(configManager config.ConfigManagerInterface, wgManager wg.WGManagerInterface, peerStorage *storage.PeerStorage, logger *logger.Logger) *Handler {
	return &Handler{
		configManager: configManager,
		wgManager:     wgManager,
		peerStorage:   peerStorage,
		logger:        logger,
	}
}

type Response struct {
	Status  string      `json:"status"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

type AddPeerRequest struct {
	PublicKey         string   `json:"public_key"`
	AllowedIPs        []string `json:"allowed_ips"`
	PersistentKeepalive *int   `json:"persistent_keepalive,omitempty"`
	Description       string   `json:"description,omitempty"`
	Endpoint          string   `json:"endpoint,omitempty"`
}

type UpdatePeerRequest struct {
	PublicKey         string   `json:"public_key"`
	AllowedIPs        []string `json:"allowed_ips,omitempty"`
	PersistentKeepalive *int   `json:"persistent_keepalive,omitempty"`
	Description       string   `json:"description,omitempty"`
	Endpoint          string   `json:"endpoint,omitempty"`
}

type RemovePeerRequest struct {
	PublicKey string `json:"public_key"`
}

func (h *Handler) writeJSON(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		h.logger.Error("Failed to encode JSON response", "error", err)
	}
}

func (h *Handler) writeError(w http.ResponseWriter, statusCode int, message string) {
	h.writeJSON(w, statusCode, Response{
		Status:  "error",
		Message: message,
	})
}

func (h *Handler) writeSuccess(w http.ResponseWriter, data interface{}) {
	resp := Response{Status: "ok"}
	if data != nil {
		resp.Data = data
	}
	h.writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) AddPeer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req AddPeerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid request body: %v", err))
		return
	}

	// Validate input
	if err := validation.ValidatePublicKey(req.PublicKey); err != nil {
		h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid public_key: %v", err))
		return
	}

	if err := validation.ValidateAllowedIPs(req.AllowedIPs); err != nil {
		h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid allowed_ips: %v", err))
		return
	}

	if req.Endpoint != "" {
		if err := validation.ValidateEndpoint(req.Endpoint); err != nil {
			h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid endpoint: %v", err))
			return
		}
	}

	if err := validation.ValidatePersistentKeepalive(req.PersistentKeepalive); err != nil {
		h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid persistent_keepalive: %v", err))
		return
	}

	// Create peer
	peer := &storage.Peer{
		PublicKey:          req.PublicKey,
		AllowedIPs:         req.AllowedIPs,
		PersistentKeepalive: req.PersistentKeepalive,
		Description:        req.Description,
		Endpoint:           req.Endpoint,
	}

	// Add peer
	if err := h.configManager.AddPeer(peer); err != nil {
		h.logger.Error("Failed to add peer", "error", err)
		h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to add peer: %v", err))
		return
	}

	h.logger.Info("Peer added", "public_key", req.PublicKey)
	h.writeSuccess(w, nil)
}

func (h *Handler) RemovePeer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req RemovePeerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid request body: %v", err))
		return
	}

	// Validate input
	if err := validation.ValidatePublicKey(req.PublicKey); err != nil {
		h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid public_key: %v", err))
		return
	}

	// Remove peer
	if err := h.configManager.RemovePeer(req.PublicKey); err != nil {
		h.logger.Error("Failed to remove peer", "error", err)
		h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to remove peer: %v", err))
		return
	}

	h.logger.Info("Peer removed", "public_key", req.PublicKey)
	h.writeSuccess(w, nil)
}

func (h *Handler) UpdatePeer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req UpdatePeerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid request body: %v", err))
		return
	}

	// Validate input
	if err := validation.ValidatePublicKey(req.PublicKey); err != nil {
		h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid public_key: %v", err))
		return
	}

	// Load existing peer
	existingPeer, err := h.peerStorage.Load(req.PublicKey)
	if err != nil {
		h.writeError(w, http.StatusNotFound, fmt.Sprintf("Peer not found: %v", err))
		return
	}

	// Update fields if provided
	if req.AllowedIPs != nil {
		if err := validation.ValidateAllowedIPs(req.AllowedIPs); err != nil {
			h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid allowed_ips: %v", err))
			return
		}
		existingPeer.AllowedIPs = req.AllowedIPs
	}

	if req.PersistentKeepalive != nil {
		if err := validation.ValidatePersistentKeepalive(req.PersistentKeepalive); err != nil {
			h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid persistent_keepalive: %v", err))
			return
		}
		existingPeer.PersistentKeepalive = req.PersistentKeepalive
	}

	if req.Description != "" {
		existingPeer.Description = req.Description
	}

	if req.Endpoint != "" {
		if err := validation.ValidateEndpoint(req.Endpoint); err != nil {
			h.writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid endpoint: %v", err))
			return
		}
		existingPeer.Endpoint = req.Endpoint
	}

	// Update peer
	if err := h.configManager.UpdatePeer(existingPeer); err != nil {
		h.logger.Error("Failed to update peer", "error", err)
		h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to update peer: %v", err))
		return
	}

	h.logger.Info("Peer updated", "public_key", req.PublicKey)
	h.writeSuccess(w, nil)
}

func (h *Handler) ListPeers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Get stored peers
	storedPeers, err := h.peerStorage.ListAll()
	if err != nil {
		h.logger.Error("Failed to list peers", "error", err)
		h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to list peers: %v", err))
		return
	}

	// Get current status from WireGuard
	status, err := h.wgManager.GetInterfaceStatus()
	if err != nil {
		h.logger.Error("Failed to get interface status", "error", err)
		// Continue with stored peers only
	}

	// Create a map of status by public key
	statusMap := make(map[string]*wg.PeerStatus)
	if status != nil {
		for i := range status.Peers {
			statusMap[status.Peers[i].PublicKey] = &status.Peers[i]
		}
	}

	// Combine stored peers with status
	type PeerInfo struct {
		PublicKey          string   `json:"public_key"`
		AllowedIPs         []string `json:"allowed_ips"`
		LatestHandshake    *int64   `json:"latest_handshake,omitempty"`
		TransferRx         int64    `json:"transfer_rx"`
		TransferTx         int64    `json:"transfer_tx"`
		Endpoint           string   `json:"endpoint,omitempty"`
		PersistentKeepalive *int    `json:"persistent_keepalive,omitempty"`
		Description        string   `json:"description,omitempty"`
	}

	var peers []PeerInfo
	for _, storedPeer := range storedPeers {
		peerInfo := PeerInfo{
			PublicKey:          storedPeer.PublicKey,
			AllowedIPs:         storedPeer.AllowedIPs,
			PersistentKeepalive: storedPeer.PersistentKeepalive,
			Description:        storedPeer.Description,
			Endpoint:           storedPeer.Endpoint,
		}

		// Merge with status if available
		if status, ok := statusMap[storedPeer.PublicKey]; ok {
			peerInfo.LatestHandshake = status.LatestHandshake
			peerInfo.TransferRx = status.TransferRx
			peerInfo.TransferTx = status.TransferTx
			if status.Endpoint != "" {
				peerInfo.Endpoint = status.Endpoint
			}
			if status.PersistentKeepalive != nil {
				peerInfo.PersistentKeepalive = status.PersistentKeepalive
			}
		}

		peers = append(peers, peerInfo)
	}

	h.writeSuccess(w, map[string]interface{}{
		"peers": peers,
	})
}

func (h *Handler) ReloadInterface(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	if err := h.wgManager.ReloadInterface(); err != nil {
		h.logger.Error("Failed to reload interface", "error", err)
		h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to reload interface: %v", err))
		return
	}

	h.writeSuccess(w, nil)
}

func (h *Handler) RestartInterface(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	if err := h.wgManager.RestartInterface(); err != nil {
		h.logger.Error("Failed to restart interface", "error", err)
		h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to restart interface: %v", err))
		return
	}

	h.writeSuccess(w, nil)
}

func (h *Handler) UpInterface(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	if err := h.wgManager.UpInterface(); err != nil {
		h.logger.Error("Failed to bring interface up", "error", err)
		h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to bring interface up: %v", err))
		return
	}

	h.writeSuccess(w, nil)
}

func (h *Handler) DownInterface(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	if err := h.wgManager.DownInterface(); err != nil {
		h.logger.Error("Failed to bring interface down", "error", err)
		h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to bring interface down: %v", err))
		return
	}

	h.writeSuccess(w, nil)
}

func (h *Handler) InterfaceStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	status, err := h.wgManager.GetInterfaceStatus()
	if err != nil {
		h.logger.Error("Failed to get interface status", "error", err)
		h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get interface status: %v", err))
		return
	}

	h.writeSuccess(w, status)
}

