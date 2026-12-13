package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestVPNLoadKeepsClientSeriesAligned(t *testing.T) {
	ctx := context.Background()
	s, err := openStore(ctx, filepath.Join(t.TempDir(), "traffic.sqlite3"), minute)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()

	for index, sample := range []map[string]counters{
		{"old": {100, 200}, "other": {100, 100}},
		{"old": {120, 220}, "other": {110, 150}},
		{"new": {10, 10}, "other": {110, 150}},
		{"new": {40, 50}, "other": {1, 2}},
		{"new": {50, 60}, "other": {2, 3}},
	} {
		if err := s.record(ctx, start+int64(index)*minute, snapshot{"wg0", "server", sample}); err != nil {
			t.Fatal(err)
		}
		if index == 2 {
			if _, err := s.rotate(ctx, "old", "new"); err != nil {
				t.Fatal(err)
			}
		}
	}
	now := start + 4*minute
	got, err := s.vpnLoad(ctx, 4*minute, minute, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Start != start || got.End != now || len(got.Clients) != 2 {
		t.Fatalf("unexpected report: %+v", got)
	}
	expected := map[string][]*counters{
		"new":   {{20, 20}, nil, {30, 40}, {10, 10}},
		"other": {{10, 50}, {0, 0}, nil, {1, 1}},
	}
	for _, client := range got.Clients {
		want, ok := expected[client.PublicKey]
		if !ok || len(client.Series) != len(want) {
			t.Fatalf("unexpected client: %+v", client)
		}
		for index, point := range client.Series {
			if (point == nil) != (want[index] == nil) || point != nil && *point != *want[index] {
				t.Errorf("client %s bucket %d = %v, want %v", client.PublicKey, index, point, want[index])
			}
		}
	}

	coarse, err := s.vpnLoad(ctx, 10*minute, 10*minute, now)
	if err != nil || coarse.End != start || len(coarse.Clients) != 0 {
		t.Fatalf("an unfinished bucket must be omitted: %+v, %v", coarse, err)
	}
}

func TestVPNLoadEndpoint(t *testing.T) {
	s, err := openStore(context.Background(), filepath.Join(t.TempDir(), "traffic.sqlite3"), minute)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	for _, tt := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/v1/traffic/load?period=1h", 200},
		{http.MethodGet, "/v1/traffic/load?period=all", 400},
		{http.MethodGet, "/v1/traffic/load?period=1h&period=7d", 400},
		{http.MethodPost, "/v1/traffic/load", 405},
	} {
		recorder := httptest.NewRecorder()
		s.handleReport(recorder, httptest.NewRequest(tt.method, tt.path, nil))
		if recorder.Code != tt.want {
			t.Errorf("%s %s: got %d, want %d", tt.method, tt.path, recorder.Code, tt.want)
		}
	}
}
