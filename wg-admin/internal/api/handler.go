package api

import (
	"encoding/json"
	"net/http"
	"strings"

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
	PublicKey           string   `json:"public_key"`
	AllowedIPs          []string `json:"allowed_ips"`
	PersistentKeepalive *int     `json:"persistent_keepalive,omitempty"`
	Description         string   `json:"description,omitempty"`
	Endpoint            string   `json:"endpoint,omitempty"`
}

type UpdatePeerRequest struct {
	PublicKey           string    `json:"public_key"`
	AllowedIPs          []string  `json:"allowed_ips,omitempty"`
	PersistentKeepalive *int      `json:"persistent_keepalive,omitempty"`
	Description         *string   `json:"description,omitempty"`
	Endpoint            *string   `json:"endpoint,omitempty"`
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
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}

	var req AddPeerRequest
	if err := h.decodeJSON(w, r, &req); err != nil {
		return
	}

	if err := validation.ValidatePublicKey(req.PublicKey); err != nil {
		h.writeValidationError(w, "public_key", err)
		return
	}
	if err := validation.ValidateAllowedIPs(req.AllowedIPs); err != nil {
		h.writeValidationError(w, "allowed_ips", err)
		return
	}
	if req.Endpoint != "" {
		if err := validation.ValidateEndpoint(req.Endpoint); err != nil {
			h.writeValidationError(w, "endpoint", err)
			return
		}
	}
	if err := validation.ValidatePersistentKeepalive(req.PersistentKeepalive); err != nil {
		h.writeValidationError(w, "persistent_keepalive", err)
		return
	}

	peer := &storage.Peer{
		PublicKey:           req.PublicKey,
		AllowedIPs:          req.AllowedIPs,
		PersistentKeepalive: req.PersistentKeepalive,
		Description:         req.Description,
		Endpoint:            req.Endpoint,
	}

	if err := h.configManager.AddPeer(peer); err != nil {
		h.writeInternalError(w, "Failed to add peer", err)
		return
	}

	h.logMutation(r, "add_peer", "public_key", req.PublicKey)
	h.writeSuccess(w, nil)
}

func (h *Handler) RemovePeer(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}

	var req RemovePeerRequest
	if err := h.decodeJSON(w, r, &req); err != nil {
		return
	}

	if err := validation.ValidatePublicKey(req.PublicKey); err != nil {
		h.writeValidationError(w, "public_key", err)
		return
	}

	if err := h.configManager.RemovePeer(req.PublicKey); err != nil {
		h.writeInternalError(w, "Failed to remove peer", err)
		return
	}

	h.logMutation(r, "remove_peer", "public_key", req.PublicKey)
	h.writeSuccess(w, nil)
}

func (h *Handler) UpdatePeer(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}

	var req UpdatePeerRequest
	if err := h.decodeJSON(w, r, &req); err != nil {
		return
	}

	if err := validation.ValidatePublicKey(req.PublicKey); err != nil {
		h.writeValidationError(w, "public_key", err)
		return
	}

	patch := config.PeerPatch{}
	if req.AllowedIPs != nil {
		if err := validation.ValidateAllowedIPs(req.AllowedIPs); err != nil {
			h.writeValidationError(w, "allowed_ips", err)
			return
		}
		patch.AllowedIPs = &req.AllowedIPs
	}
	if req.PersistentKeepalive != nil {
		if err := validation.ValidatePersistentKeepalive(req.PersistentKeepalive); err != nil {
			h.writeValidationError(w, "persistent_keepalive", err)
			return
		}
		patch.PersistentKeepalive = req.PersistentKeepalive
	}
	if req.Description != nil {
		patch.Description = req.Description
	}
	if req.Endpoint != nil {
		if err := validation.ValidateEndpoint(*req.Endpoint); err != nil {
			h.writeValidationError(w, "endpoint", err)
			return
		}
		patch.Endpoint = req.Endpoint
	}

	if err := h.configManager.UpdatePeerFields(req.PublicKey, patch); err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.writeError(w, http.StatusNotFound, "Peer not found")
			return
		}
		h.writeInternalError(w, "Failed to update peer", err)
		return
	}

	h.logMutation(r, "update_peer", "public_key", req.PublicKey)
	h.writeSuccess(w, nil)
}

func (h *Handler) ListPeers(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodGet) {
		return
	}

	storedPeers, err := h.peerStorage.ListAll()
	if err != nil {
		h.writeInternalError(w, "Failed to list peers", err)
		return
	}

	status, err := h.wgManager.GetInterfaceStatus()
	if err != nil {
		h.logger.Error("Failed to get interface status", "error", err)
	}

	statusMap := make(map[string]*wg.PeerStatus)
	if status != nil {
		for i := range status.Peers {
			statusMap[status.Peers[i].PublicKey] = &status.Peers[i]
		}
	}

	type PeerInfo struct {
		PublicKey           string   `json:"public_key"`
		AllowedIPs          []string `json:"allowed_ips"`
		LatestHandshake     *int64   `json:"latest_handshake,omitempty"`
		TransferRx          int64    `json:"transfer_rx"`
		TransferTx          int64    `json:"transfer_tx"`
		Endpoint            string   `json:"endpoint,omitempty"`
		PersistentKeepalive *int     `json:"persistent_keepalive,omitempty"`
		Description         string   `json:"description,omitempty"`
	}

	var peers []PeerInfo
	for _, storedPeer := range storedPeers {
		peerInfo := PeerInfo{
			PublicKey:           storedPeer.PublicKey,
			AllowedIPs:          storedPeer.AllowedIPs,
			PersistentKeepalive: storedPeer.PersistentKeepalive,
			Description:         storedPeer.Description,
			Endpoint:            storedPeer.Endpoint,
		}

		if st, ok := statusMap[storedPeer.PublicKey]; ok {
			peerInfo.LatestHandshake = st.LatestHandshake
			peerInfo.TransferRx = st.TransferRx
			peerInfo.TransferTx = st.TransferTx
			if st.Endpoint != "" {
				peerInfo.Endpoint = st.Endpoint
			}
			if st.PersistentKeepalive != nil {
				peerInfo.PersistentKeepalive = st.PersistentKeepalive
			}
		}

		peers = append(peers, peerInfo)
	}

	h.writeSuccess(w, map[string]interface{}{
		"peers": peers,
	})
}

func (h *Handler) ReloadInterface(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}
	if err := h.configManager.ApplyConfig(); err != nil {
		h.writeInternalError(w, "Failed to reload interface", err)
		return
	}
	h.logMutation(r, "reload_interface")
	h.writeSuccess(w, nil)
}

func (h *Handler) RestartInterface(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}
	if err := h.wgManager.RestartInterface(); err != nil {
		h.writeInternalError(w, "Failed to restart interface", err)
		return
	}
	h.logMutation(r, "restart_interface")
	h.writeSuccess(w, nil)
}

func (h *Handler) UpInterface(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}
	if err := h.wgManager.UpInterface(); err != nil {
		h.writeInternalError(w, "Failed to bring interface up", err)
		return
	}
	h.logMutation(r, "up_interface")
	h.writeSuccess(w, nil)
}

func (h *Handler) DownInterface(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}
	if err := h.wgManager.DownInterface(); err != nil {
		h.writeInternalError(w, "Failed to bring interface down", err)
		return
	}
	h.logMutation(r, "down_interface")
	h.writeSuccess(w, nil)
}

func (h *Handler) InterfaceStatus(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodGet) {
		return
	}
	status, err := h.wgManager.GetInterfaceStatus()
	if err != nil {
		h.writeInternalError(w, "Failed to get interface status", err)
		return
	}
	h.writeSuccess(w, status)
}
