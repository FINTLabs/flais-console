package main

import (
	"log/slog"
	"os"
	"testing"
	"time"
)

func TestLoadConfig(t *testing.T) {
	disableDatabase(t)
	for _, tc := range []struct {
		name, addr, level string
		want              config
	}{
		{"defaults", "", "", config{addr: "127.0.0.1:8080", level: slog.LevelInfo}},
		{"overrides", "[::1]:9090", "debug", config{addr: "[::1]:9090", level: slog.LevelDebug}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HTTP_ADDR", tc.addr)
			t.Setenv("LOG_LEVEL", tc.level)
			got, err := loadConfig()
			if err != nil || got != tc.want {
				t.Fatalf("loadConfig() = %+v, %v, want %+v, nil", got, err, tc.want)
			}
		})
	}
}

func TestInvalidConfig(t *testing.T) {
	disableDatabase(t)
	for _, tc := range []struct{ addr, level string }{
		{"localhost:8080", "invalid"},
		{"localhost", "info"},
		{"localhost:65536", "info"},
		{"localhost:", "info"},
	} {
		t.Setenv("HTTP_ADDR", tc.addr)
		t.Setenv("LOG_LEVEL", tc.level)
		if _, err := loadConfig(); err == nil {
			t.Errorf("accepted HTTP_ADDR=%q LOG_LEVEL=%q", tc.addr, tc.level)
		}
	}
}

func disableDatabase(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "")
	if err := os.Unsetenv("DATABASE_URL"); err != nil {
		t.Fatal(err)
	}
}

func TestDatabaseConfig(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("LOG_LEVEL", "")
	for _, raw := range []string{"", "not a url", "https://host/db", "postgres://user:secret@host:bad/db", "postgres:///db", "postgres://host/db?sslmode=bad"} {
		t.Setenv("DATABASE_URL", raw)
		if _, err := loadConfig(); err == nil || err.Error() != "invalid DATABASE_URL: expected a PostgreSQL URL with a host" {
			t.Fatal("expected a sanitized configuration error")
		}
	}
	t.Setenv("DATABASE_URL", "postgresql://user:secret@localhost:5432/db?sslmode=require")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.db == nil || cfg.db.MaxConns != 5 || cfg.db.ConnConfig.ConnectTimeout != 2*time.Second || cfg.db.ConnConfig.TLSConfig == nil {
		t.Fatal("unexpected database configuration")
	}
}
