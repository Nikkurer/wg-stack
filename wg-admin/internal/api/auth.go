package api

import (
	"net/http"
	"strconv"
	"strings"

	"wg-admin/internal/logger"
)

func ParseAllowedUIDs(raw string) map[int]struct{} {
	allowed := make(map[int]struct{})
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		uid, err := strconv.Atoi(part)
		if err != nil {
			continue
		}
		allowed[uid] = struct{}{}
	}
	return allowed
}

func RequireAllowedUID(allowed map[int]struct{}, log *logger.Logger, next http.HandlerFunc) http.HandlerFunc {
	if len(allowed) == 0 {
		return next
	}

	return func(w http.ResponseWriter, r *http.Request) {
		cred, ok := PeerCredFromContext(r.Context())
		if !ok {
			if log != nil {
				log.Info("API request rejected: peer credentials unavailable", "path", r.URL.Path)
			}
			writePlainError(w, http.StatusForbidden, "Forbidden")
			return
		}
		if _, ok := allowed[cred.UID]; !ok {
			if log != nil {
				log.Info("API request rejected: UID not allowed", "uid", cred.UID, "path", r.URL.Path)
			}
			writePlainError(w, http.StatusForbidden, "Forbidden")
			return
		}
		next(w, r)
	}
}

func writePlainError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(`{"status":"error","message":"` + message + `"}`))
}
