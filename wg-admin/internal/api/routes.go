package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"regexp"
	"time"
)

// Only exact ASCII names (IDNs use A-labels) reach the fixed route helper.
var domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+([a-z]{2,63}|xn--[a-z0-9-]{1,59})$`)

type routeRequest struct {
	Action string `json:"action"`
	Name   string `json:"name"`
}

func (q routeRequest) valid() bool {
	switch q.Action {
	case "list", "refresh":
		return q.Name == ""
	case "add", "remove", "check":
		return len(q.Name) <= 253 && domainName.MatchString(q.Name)
	}
	return false
}

func (h *Handler) EURoutes(w http.ResponseWriter, r *http.Request) {
	if !h.requireMethod(w, r, http.MethodPost) {
		return
	}
	var q routeRequest
	if h.decodeJSON(w, r, &q) != nil {
		return
	}
	if !q.valid() {
		h.writeError(w, 400, "invalid")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/local/bin/wg_force_eu.py", "--managed", q.Action, q.Name)
	cmd.WaitDelay = 300 * time.Millisecond
	output, err := cmd.Output()
	if err != nil {
		h.writeInternalError(w, "EU route helper failed", err)
		return
	}
	var data map[string]any
	if err := json.Unmarshal(output, &data); err != nil || data == nil {
		h.writeInternalError(w, "Invalid route response", err)
		return
	}
	if code, ok := data["error"].(string); ok {
		h.writeError(w, 422, code)
		return
	}
	if q.Action != "list" {
		h.logMutation(r, "eu."+q.Action, "name", q.Name)
	}
	h.writeSuccess(w, data)
}
