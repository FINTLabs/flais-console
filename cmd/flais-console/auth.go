package main

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"strings"

	"github.com/FINTLabs/flais-console/internal/auth/authn"
)

type oAuthConfig struct {
	// Issuer The issuer of the OAuth 2.0 client to use for the OAuth login flow.
	Issuer string

	// ClientID The ID of the OAuth 2.0 client to use for the OAuth login flow.
	ClientID string

	// ClientSecret The client secret to use for the OAuth login flow.
	ClientSecret string

	// RedirectURL The URL that the issuer will redirect back to after performing authentication.
	RedirectURL string

	// AdditionalScopes is a list of additional scopes to request in the OAuth login flow.
	AdditionalScopes []string
}

var oAuthEnv = []string{"OAUTH_ISSUER", "OAUTH_CLIENT_ID", "OAUTH_CLIENT_SECRET", "OAUTH_REDIRECT_URL", "OAUTH_ADDITIONAL_SCOPES"}

// loadOAuth returns nil when no OAUTH_* setting is present, which leaves the
// console API and sign-in routes unmounted.
func loadOAuth(databaseConfigured bool) (*oAuthConfig, error) {
	configured := false
	for _, key := range oAuthEnv {
		if _, set := os.LookupEnv(key); set {
			configured = true
		}
	}
	if !configured {
		return nil, nil
	}
	if !databaseConfigured {
		return nil, errors.New("OAuth login requires DATABASE_URL")
	}
	cfg := &oAuthConfig{
		Issuer:       os.Getenv("OAUTH_ISSUER"),
		ClientID:     os.Getenv("OAUTH_CLIENT_ID"),
		ClientSecret: os.Getenv("OAUTH_CLIENT_SECRET"),
		RedirectURL:  os.Getenv("OAUTH_REDIRECT_URL"),
	}
	for scope := range strings.SplitSeq(os.Getenv("OAUTH_ADDITIONAL_SCOPES"), ",") {
		if scope = strings.TrimSpace(scope); scope != "" {
			cfg.AdditionalScopes = append(cfg.AdditionalScopes, scope)
		}
	}
	if !absoluteURL(cfg.Issuer) {
		return nil, errors.New("invalid OAUTH_ISSUER")
	}
	if strings.TrimSpace(cfg.ClientID) == "" {
		return nil, errors.New("missing OAUTH_CLIENT_ID")
	}
	if strings.TrimSpace(cfg.ClientSecret) == "" {
		return nil, errors.New("missing OAUTH_CLIENT_SECRET")
	}
	if !absoluteURL(cfg.RedirectURL) {
		return nil, errors.New("invalid OAUTH_REDIRECT_URL")
	}
	return cfg, nil
}

func absoluteURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil
}

func setupAuthHandler(ctx context.Context, cfg oAuthConfig, log *slog.Logger) (authn.Handler, error) {
	cf, err := authn.NewOIDC(ctx, cfg.Issuer, cfg.ClientID, cfg.ClientSecret, cfg.RedirectURL, cfg.AdditionalScopes)
	if err != nil {
		return nil, err
	}
	return authn.New(cf, log), nil
}
