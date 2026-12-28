package main

import (
	"log/slog"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	for _, tc := range []struct {
		name, addr, level string
		want              config
	}{
		{"defaults", "", "", config{"127.0.0.1:8080", slog.LevelInfo}},
		{"overrides", "[::1]:9090", "debug", config{"[::1]:9090", slog.LevelDebug}},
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
