package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbes(t *testing.T) {
	handler := NewHandler()
	for _, path := range []string{"/healthz", "/readyz"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if len(body) != 1 || body["status"] != "ok" {
				t.Errorf("unexpected body %v", body)
			}
		})
	}
}

func TestRouteErrors(t *testing.T) {
	handler := NewHandler()
	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{"GET", "/unknown", http.StatusNotFound},
		{"POST", "/healthz", http.StatusMethodNotAllowed},
		{"POST", "/readyz", http.StatusMethodNotAllowed},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("%s %s returned %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}
