package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	path := t.TempDir() + "/health.json"
	for _, tc := range []struct {
		name string
		age  int
		want int
	}{{"dns", 50, 200}, {"dns", 200, 503}, {"eu6", 320, 200}, {"ru4", 430, 503}} {
		data := fmt.Sprintf(`{"%s":{"checked":%d,"secret":"omit"}}`, tc.name, time.Now().Unix()-int64(tc.age))
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		healthHandler(path)(w, httptest.NewRequest("GET", "/v1/health", nil))
		if w.Code != tc.want || strings.Contains(w.Body.String(), "secret") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
