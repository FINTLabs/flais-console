package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func TestProbes(t *testing.T) {
	handler := NewHandler(nil, nil)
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
	handler := NewHandler(nil, nil)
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

func TestReadiness(t *testing.T) {
	calls := 0
	handler := NewHandler(func(context.Context) error {
		calls++
		if calls == 1 {
			return errors.New("postgres://user:secret@host/db: permission denied for users")
		}
		return nil
	}, nil)
	for _, tc := range []struct {
		path  string
		code  int
		body  string
		calls int
	}{
		{"/healthz", 200, `{"status":"ok"}`, 0},
		{"/readyz", 503, `{"status":"unavailable"}`, 1},
		{"/readyz", 200, `{"status":"ok"}`, 2},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", tc.path, nil))
		if rec.Code != tc.code || rec.Body.String() != tc.body || rec.Header().Get("Content-Type") != "application/json" || calls != tc.calls {
			t.Errorf("%s: status %d, body %q, calls %d", tc.path, rec.Code, rec.Body, calls)
		}
	}
}

func TestReadinessTimeout(t *testing.T) {
	for _, deadline := range []time.Duration{time.Second, 5 * time.Second} {
		synctest.Test(t, func(t *testing.T) {
			handler := NewHandler(func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			}, nil)
			start := time.Now()
			ctx, cancel := context.WithTimeout(t.Context(), deadline)
			defer cancel()
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, "GET", "/readyz", nil))
			if rec.Code != 503 || time.Since(start) != min(deadline, 2*time.Second) {
				t.Errorf("got %d after %v", rec.Code, time.Since(start))
			}
		})
	}
}
