package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"wg-admin/internal/logger"
)

func TestParseAllowedUIDs(t *testing.T) {
	allowed := ParseAllowedUIDs("0, 1000, ,bad,1000")
	if len(allowed) != 2 {
		t.Fatalf("expected 2 UIDs, got %d", len(allowed))
	}
	if _, ok := allowed[0]; !ok {
		t.Fatal("expected UID 0")
	}
	if _, ok := allowed[1000]; !ok {
		t.Fatal("expected UID 1000")
	}
}

func TestRequireAllowedUID_emptyAllowlist(t *testing.T) {
	called := false
	handler := RequireAllowedUID(nil, logger.NewLogger(), func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	req := httptest.NewRequest(http.MethodPost, "/peer/add", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if !called {
		t.Fatal("expected handler to be called when allowlist is empty")
	}
}

func TestRequireAllowedUID_rejectsMissingCred(t *testing.T) {
	handler := RequireAllowedUID(map[int]struct{}{0: {}}, logger.NewLogger(), func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not be called")
	})

	req := httptest.NewRequest(http.MethodPost, "/peer/add", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestRequireAllowedUID_rejectsDisallowedUID(t *testing.T) {
	handler := RequireAllowedUID(map[int]struct{}{0: {}}, logger.NewLogger(), func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not be called")
	})

	req := httptest.NewRequest(http.MethodPost, "/peer/add", nil)
	req = req.WithContext(ContextWithPeerCred(req.Context(), PeerCred{UID: 1000}))
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestRequireAllowedUID_allowsListedUID(t *testing.T) {
	called := false
	handler := RequireAllowedUID(map[int]struct{}{1000: {}}, logger.NewLogger(), func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	req := httptest.NewRequest(http.MethodPost, "/peer/add", nil)
	req = req.WithContext(ContextWithPeerCred(req.Context(), PeerCred{UID: 1000}))
	rec := httptest.NewRecorder()
	handler(rec, req)

	if !called {
		t.Fatal("expected handler to be called for allowed UID")
	}
}
