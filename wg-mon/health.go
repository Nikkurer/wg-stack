package main

import (
	"encoding/json"
	"net/http"
	"os"
	"time"
)

// Only expose the probe's public fields, never command output or client keys.
type healthResult struct {
	Checked   int64 `json:"checked"`
	Failures  int   `json:"failures"`
	Since     int64 `json:"since"`
	Recovered int64 `json:"recovered"`
}

func healthHandler(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := os.ReadFile(path)
		var checks map[string]healthResult
		now := time.Now().Unix()
		valid := err == nil && json.Unmarshal(raw, &checks) == nil && len(checks) > 0
		for name, c := range checks {
			limit := int64(180)
			switch name {
			case "bgp", "eu4", "eu6", "ru4":
				limit = 420
			}
			if c.Checked > now+5 || now-c.Checked > limit || c.Failures < 0 || (c.Failures > 0 && (c.Since <= 0 || c.Since > c.Checked)) {
				valid = false
			}
		}
		if !valid {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "probe_unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, checks)
	}
}
