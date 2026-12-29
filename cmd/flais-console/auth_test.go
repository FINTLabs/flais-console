package main

import (
	"os"
	"slices"
	"testing"
)

func disableOAuth(t *testing.T) {
	t.Helper()
	for _, key := range oAuthEnv {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOAuthConfig(t *testing.T) {
	disableOAuth(t)
	if cfg, err := loadOAuth(false); cfg != nil || err != nil {
		t.Fatal("expected disabled OAuth")
	}
	t.Setenv("OAUTH_CLIENT_ID", "console")
	if _, err := loadOAuth(false); err == nil {
		t.Fatal("accepted OAuth without a database")
	}
	if _, err := loadOAuth(true); err == nil {
		t.Fatal("accepted partial OAuth configuration")
	}
	t.Setenv("OAUTH_ISSUER", "https://login.microsoftonline.com/tenant/v2.0")
	t.Setenv("OAUTH_CLIENT_SECRET", "private")
	t.Setenv("OAUTH_REDIRECT_URL", "https://console.example.org/oauth2/callback")
	t.Setenv("OAUTH_ADDITIONAL_SCOPES", " offline_access, ,User.Read")
	cfg, err := loadOAuth(true)
	if err != nil || !slices.Equal(cfg.AdditionalScopes, []string{"offline_access", "User.Read"}) {
		t.Fatal("valid configuration", err)
	}
	for _, pair := range [][2]string{
		{"OAUTH_ISSUER", ""}, {"OAUTH_ISSUER", "login.example.org"},
		{"OAUTH_CLIENT_ID", " "}, {"OAUTH_CLIENT_SECRET", ""},
		{"OAUTH_REDIRECT_URL", "/oauth2/callback"}, {"OAUTH_REDIRECT_URL", "https://user@example.org/oauth2/callback"},
	} {
		t.Run(pair[0]+"="+pair[1], func(t *testing.T) {
			t.Setenv(pair[0], pair[1])
			if _, err := loadOAuth(true); err == nil {
				t.Fatal("accepted invalid OAuth configuration")
			}
		})
	}
}
