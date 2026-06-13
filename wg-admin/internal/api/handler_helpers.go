package api

import (
	"encoding/json"
	"errors"
	"net/http"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

func (h *Handler) requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method != method {
		h.writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return false
	}
	return true
}

func (h *Handler) decodeJSON(w http.ResponseWriter, r *http.Request, dst interface{}) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			h.writeError(w, http.StatusRequestEntityTooLarge, "Request body too large")
			return err
		}
		h.writeError(w, http.StatusBadRequest, "Invalid request body")
		return err
	}
	return nil
}

func (h *Handler) writeValidationError(w http.ResponseWriter, field string, err error) {
	h.logger.Error("Validation failed", "field", field, "error", err)
	h.writeError(w, http.StatusBadRequest, "Invalid "+field)
}

func (h *Handler) writeInternalError(w http.ResponseWriter, message string, err error) {
	h.logger.Error(message, "error", err)
	h.writeError(w, http.StatusInternalServerError, "Internal error")
}

func (h *Handler) logMutation(r *http.Request, action string, fields ...interface{}) {
	args := make([]interface{}, 0, len(fields)+8)
	args = append(args, "action", action)
	if cred, ok := PeerCredFromContext(r.Context()); ok {
		args = append(args, "uid", cred.UID, "pid", cred.PID, "gid", cred.GID)
	}
	args = append(args, fields...)
	h.logger.Info("API mutation", args...)
}
