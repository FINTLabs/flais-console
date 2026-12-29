package main

import (
	"log/slog"
	"os"
	"testing"
	"time"
)

func disableSync(t *testing.T) {
	disableOAuth(t)
	t.Helper()
	for _, key := range []string{"USERSYNC_ENABLED", "USERSYNC_INTERVAL"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadConfig(t *testing.T) {
	disableSync(t)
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
	disableSync(t)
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
	disableSync(t)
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

func TestSyncConfig(t *testing.T) {
	disableSync(t)
	t.Setenv("USERSYNC_ENABLED", "false")
	t.Setenv("AZURE_FEDERATED_TOKEN_FILE", "")
	if w, err := loadSync(false); w != nil || err != nil {
		t.Fatal("disabled worker")
	}
	t.Setenv("USERSYNC_ENABLED", "true")
	if _, err := loadSync(false); err == nil {
		t.Fatal("missing database")
	}
	path := t.TempDir() + "/token"
	if err := os.WriteFile(path, []byte("fake"), 0600); err != nil {
		t.Fatal(err)
	}
	const dev = "aa000000-0000-0000-0000-000000000001"
	t.Setenv("USERSYNC_DEVELOPERS_GROUP_ID", dev)
	t.Setenv("USERSYNC_ADMINISTRATORS_GROUP_ID", "aa000000-0000-0000-0000-000000000002")
	t.Setenv("AZURE_TENANT_ID", "aa000000-0000-0000-0000-000000000003")
	t.Setenv("AZURE_CLIENT_ID", "aa000000-0000-0000-0000-000000000004")
	t.Setenv("AZURE_FEDERATED_TOKEN_FILE", path)
	if w, err := loadSync(true); err != nil || w.Interval != 5*time.Minute {
		t.Fatal("default interval", err)
	}
	for _, tc := range []struct{ key, value string }{
		{"USERSYNC_ENABLED", "invalid"}, {"USERSYNC_INTERVAL", "0s"}, {"USERSYNC_INTERVAL", "-1s"}, {"USERSYNC_INTERVAL", "junk"},
		{"AZURE_CLIENT_ID", ""}, {"AZURE_TENANT_ID", "bad"}, {"USERSYNC_ADMINISTRATORS_GROUP_ID", dev},
		{"USERSYNC_DEVELOPERS_GROUP_ID", "00000000-0000-0000-0000-000000000000"}, {"AZURE_FEDERATED_TOKEN_FILE", path + "missing"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := loadSync(true); err == nil {
				t.Fatal("accepted malformed config")
			}
		})
	}
}
