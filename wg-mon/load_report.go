package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"net/url"
	"time"
)

var loadResolutions = map[string]int64{"1h": minute, "24h": 10 * minute, "7d": hour, "30d": hour}

type clientLoad struct {
	ClientID  string      `json:"client_id"`
	PublicKey string      `json:"public_key"`
	Series    []*counters `json:"series"`
}

type loadReport struct {
	Start      int64        `json:"start"`
	End        int64        `json:"end"`
	Resolution int64        `json:"resolution"`
	Clients    []clientLoad `json:"clients"`
}

func (s *store) vpnLoad(ctx context.Context, window, resolution, now int64) (*loadReport, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	source, err := loadSource(ctx, tx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	// Only graph finished buckets, so a partial ten-minute/hourly bucket
	// cannot look like a sudden drop in rate.
	end := s.reportEnd(source, now) / resolution * resolution
	result := &loadReport{Start: end - window, End: end, Resolution: resolution, Clients: []clientLoad{}}
	peers, err := loadPeers(ctx, tx, "ORDER BY client_id, first_seen, public_key")
	if err != nil {
		return nil, err
	}
	for len(peers) > 0 {
		n := 1
		for n < len(peers) && peers[n].id == peers[0].id {
			n++
		}
		group := peers[:n]
		peers = peers[n:]
		first, latest := group[0], group[n-1]
		if first.first >= end || latest.seen <= result.Start {
			continue
		}
		report, err := buildReport(ctx, tx, group, latest.key, window, resolution, now, end)
		if err != nil {
			return nil, err
		}
		series := make([]*counters, window/resolution)
		for _, p := range report.Series {
			if p.RX != nil && p.TX != nil && len(p.Flags) == 0 && p.Start >= first.first {
				series[(p.Start-result.Start)/resolution] = &counters{RX: *p.RX, TX: *p.TX}
			}
		}
		result.Clients = append(result.Clients, clientLoad{first.id, latest.key, series})
	}
	return result, nil
}

func (s *store) handleLoad(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSON(w, 405, map[string]string{"error": "method_not_allowed"})
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	period := q.Get("period")
	if !q.Has("period") {
		period = "24h"
	}
	resolution := loadResolutions[period]
	if err != nil || len(q) > 1 || len(q["period"]) > 1 || (len(q) == 1 && !q.Has("period")) || resolution == 0 {
		writeJSON(w, 400, map[string]string{"error": "invalid_request"})
		return
	}
	result, err := s.vpnLoad(r.Context(), periods[period], resolution, time.Now().Unix())
	if err != nil {
		log.Printf("Read VPN load report: %v", err)
		writeJSON(w, 503, map[string]string{"error": "storage_unavailable"})
		return
	}
	writeJSON(w, 200, result)
}
