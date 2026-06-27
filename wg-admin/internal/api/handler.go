package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"wg-admin/internal/logger"
	"wg-admin/internal/service"
)

type Handler struct {
	service *service.PeerService
	logger  *logger.Logger
}

func NewHandler(svc *service.PeerService, logger *logger.Logger) *Handler {
	return &Handler{service: svc, logger: logger}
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
	PublicKey           string   `json:"public_key"`
	AllowedIPs          []string `json:"allowed_ips,omitempty"`
	PersistentKeepalive *int     `json:"persistent_keepalive,omitempty"`
	Description         *string  `json:"description,omitempty"`
	Endpoint            *string  `json:"endpoint,omitempty"`
}

type RemovePeerRequest struct {
	PublicKey string `json:"public_key"`
}

type RotatePeerRequest struct {
	OldPublicKey string `json:"old_public_key"`
	NewPublicKey string `json:"new_public_key"`
}

type RestoreConfigRequest struct {
	Backup string `json:"backup,omitempty"`
}

func (h *Handler) writeJSON(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		h.logger.Error("Failed to encode JSON response", "error", err)
	}
}

func (h *Handler) writeError(w http.ResponseWriter, statusCode int, message string) {
	h.writeJSON(w, statusCode, Response{Status: "error", Message: message})
}

func (h *Handler) writeSuccess(w http.ResponseWriter, data interface{}) {
	resp := Response{Status: "ok"}
	if data != nil {
		resp.Data = data
	}
	h.writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleValidationError(w http.ResponseWriter, err error) {
	field := "input"
	switch {
	case strings.Contains(err.Error(), "public_key"):
		field = "public_key"
	case strings.Contains(err.Error(), "allowed_ips"):
		field = "allowed_ips"
	case strings.Contains(err.Error(), "endpoint"):
		field = "endpoint"
	case strings.Contains(err.Error(), "persistent_keepalive"):
		field = "persistent_keepalive"
	case strings.Contains(err.Error(), "old_public_key"):
		field = "old_public_key"
	case strings.Contains(err.Error(), "new_public_key"):
		field = "new_public_key"
	case strings.Contains(err.Error(), "backup"):
		field = "backup"
	}
	h.writeValidationError(w, field, err)
}

func (h *Handler) AddPeer(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}
	var req AddPeerRequest
	if err := h.decodeJSON(w, r, &req); err != nil {
		return
	}
	if err := h.service.AddPeer(service.AddPeerInput(req)); err != nil {
		if strings.HasPrefix(err.Error(), "invalid ") {
			h.handleValidationError(w, err)
			return
		}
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
	if err := h.service.RemovePeer(req.PublicKey); err != nil {
		if strings.HasPrefix(err.Error(), "invalid ") {
			h.handleValidationError(w, err)
			return
		}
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
	if err := h.service.UpdatePeer(service.UpdatePeerInput(req)); err != nil {
		if strings.HasPrefix(err.Error(), "invalid ") {
			h.handleValidationError(w, err)
			return
		}
		if service.IsNotFound(err) {
			h.writeError(w, http.StatusNotFound, "Peer not found")
			return
		}
		h.writeInternalError(w, "Failed to update peer", err)
		return
	}
	h.logMutation(r, "update_peer", "public_key", req.PublicKey)
	h.writeSuccess(w, nil)
}

func (h *Handler) RotatePeer(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}
	var req RotatePeerRequest
	if err := h.decodeJSON(w, r, &req); err != nil {
		return
	}
	if err := h.service.RotatePeer(service.RotatePeerInput(req)); err != nil {
		if strings.HasPrefix(err.Error(), "invalid ") {
			h.handleValidationError(w, err)
			return
		}
		if service.IsNotFound(err) {
			h.writeError(w, http.StatusNotFound, "Peer not found")
			return
		}
		if service.IsAlreadyExists(err) {
			h.writeError(w, http.StatusBadRequest, "Peer already exists")
			return
		}
		h.writeInternalError(w, "Failed to rotate peer key", err)
		return
	}
	h.logMutation(r, "rotate_peer", "old_public_key", req.OldPublicKey, "new_public_key", req.NewPublicKey)
	h.writeSuccess(w, nil)
}

func (h *Handler) RestoreConfig(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}
	var req RestoreConfigRequest
	if err := h.decodeJSON(w, r, &req); err != nil {
		return
	}
	restoredFrom, err := h.service.RestoreConfig(req.Backup)
	if err != nil {
		if strings.Contains(err.Error(), "invalid backup") {
			h.writeError(w, http.StatusBadRequest, "Invalid backup name")
			return
		}
		if service.IsNotFound(err) {
			h.writeError(w, http.StatusNotFound, "Backup not found")
			return
		}
		h.writeInternalError(w, "Failed to restore config", err)
		return
	}
	h.logMutation(r, "restore_config", "backup", restoredFrom)
	h.writeSuccess(w, map[string]interface{}{"restored_from": restoredFrom})
}

func (h *Handler) PeerDrift(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodGet) {
		return
	}
	report, err := h.service.DetectDrift()
	if err != nil {
		h.writeInternalError(w, "Failed to detect peer drift", err)
		return
	}
	h.writeSuccess(w, report)
}

func (h *Handler) ListAllocatedIPs(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodGet) {
		return
	}
	report, err := h.service.ListAllocatedIPs()
	if err != nil {
		h.writeInternalError(w, "Failed to list allocated IPs", err)
		return
	}
	h.writeSuccess(w, report)
}

func (h *Handler) ListPeers(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodGet) {
		return
	}
	peers, err := h.service.ListPeers()
	if err != nil {
		h.writeInternalError(w, "Failed to list peers", err)
		return
	}
	h.writeSuccess(w, map[string]interface{}{"peers": peers})
}

func (h *Handler) ImportFromWG(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}
	result, err := h.service.ImportFromWG()
	if err != nil {
		if strings.Contains(err.Error(), "interface is down") {
			h.writeError(w, http.StatusBadRequest, "Interface is down")
			return
		}
		h.writeInternalError(w, "Failed to import peers from WireGuard", err)
		return
	}
	h.logMutation(r, "import_from_wg", "imported", len(result.Imported), "updated", len(result.Updated))
	h.writeSuccess(w, result)
}

func (h *Handler) ReloadInterface(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}
	if err := h.service.ReloadInterface(); err != nil {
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
	if err := h.service.RestartInterface(); err != nil {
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
	if err := h.service.UpInterface(); err != nil {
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
	if err := h.service.DownInterface(); err != nil {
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
	status, err := h.service.InterfaceStatus()
	if err != nil {
		h.writeInternalError(w, "Failed to get interface status", err)
		return
	}
	h.writeSuccess(w, status)
}
