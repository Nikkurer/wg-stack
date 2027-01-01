package api

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouteRequest(t *testing.T) {
	for _, q := range []routeRequest{{"list", ""}, {"add", "www.example.org"}, {"remove", "ex-2.net"}, {"check", "xn--e1afmkfd.xn--p1ai"}, {"refresh", ""}} {
		if !q.valid() {
			t.Error(q)
		}
	}
	for _, q := range []routeRequest{{"add", "127.0.0.1"}, {"add", "bad..com"}, {"add", "-bad.com"}, {"add", "bad-.com"}, {"add", "localhost"}, {"add", "a.com/abc"}, {"remove", ""}, {"check", "x.com;id"}, {"refresh", "x.net"}, {"shell", ""}, {"add", strings.Repeat("x", 64) + ".com"}} {
		if q.valid() {
			t.Error(q)
		}
	}
}

func TestRouteGuard(t *testing.T) {
	h := &Handler{}
	req := httptest.NewRequest("POST", "/routes/eu", strings.NewReader(`{"action":"add","name":"@dns"}`))
	w := httptest.NewRecorder()
	RequireAllowedUID(ParseAllowedUIDs("1000"), nil, h.EURoutes)(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	h.EURoutes(w, req)
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}
