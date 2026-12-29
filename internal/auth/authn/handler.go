package authn

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/FINTLabs/flais-console/internal/session"
	"github.com/FINTLabs/flais-console/internal/user"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
)

const (
	RedirectURICookie = "redirecturi"
	OAuthStateCookie  = "oauthstate"
	SessionCookieName = "session_id"
	IDTokenKey        = "id_token"
)

type OAuth2 interface {
	Exchange(ctx context.Context, code string, opts ...oauth2.AuthCodeOption) (*oauth2.Token, error)
	AuthCodeURL(state string, opts ...oauth2.AuthCodeOption) string
	Verify(ctx context.Context, rawIDToken string) (*oidc.IDToken, error)
}

type Handler interface {
	Login(w http.ResponseWriter, r *http.Request)
	Callback(w http.ResponseWriter, r *http.Request)
	Logout(w http.ResponseWriter, r *http.Request)
	SetSessionCookie(w http.ResponseWriter, session *session.Session)
	DeleteCookie(w http.ResponseWriter, name string)
}

type handler struct {
	oauth2Config OAuth2
	log          *slog.Logger
}

func New(oauth2Config OAuth2, log *slog.Logger) Handler {
	return &handler{
		oauth2Config: oauth2Config,
		log:          log,
	}
}

type claims struct {
	Email string
}

func (h *handler) Login(w http.ResponseWriter, r *http.Request) {
	redirectURI := r.URL.Query().Get("redirect_uri")
	if isValidRedirectPath(redirectURI) {
		http.SetCookie(w, &http.Cookie{
			Name:     RedirectURICookie,
			Value:    redirectURI,
			Path:     "/",
			Expires:  time.Now().Add(30 * time.Minute),
			SameSite: http.SameSiteLaxMode,
			Secure:   true,
			HttpOnly: true,
		})
	}

	oauthState := uuid.New().String()
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookie,
		Value:    oauthState,
		Path:     "/",
		Expires:  time.Now().Add(30 * time.Minute),
		SameSite: http.SameSiteLaxMode,
		Secure:   true,
		HttpOnly: true,
	})

	opts := []oauth2.AuthCodeOption{oauth2.SetAuthURLParam("prompt", "select_account")}

	loginHint := r.URL.Query().Get("login_hint")
	if len(loginHint) > 0 {
		opts = append(opts, oauth2.SetAuthURLParam("login_hint", loginHint))
	}

	http.Redirect(w, r, h.oauth2Config.AuthCodeURL(oauthState, opts...), http.StatusFound)
}

func (h *handler) Callback(w http.ResponseWriter, r *http.Request) {
	frontendURL := "/"

	redirectURIRaw, err := r.Cookie(RedirectURICookie)
	if err == nil {
		if redirectPath, err := url.QueryUnescape(redirectURIRaw.Value); err == nil {
			if isValidRedirectPath(redirectPath) {
				frontendURL = redirectPath
			}
		}
	}

	h.DeleteCookie(w, RedirectURICookie)
	code := r.URL.Query().Get("code")
	if len(code) == 0 {
		h.log.Error("check code param", "error", fmt.Errorf("missing query parameter"))
		http.Redirect(w, r, "/?error=unauthenticated", http.StatusFound)
		return
	}

	oauthCookie, err := r.Cookie(OAuthStateCookie)
	if err != nil {
		h.log.Error("missing oauth state cookie", "error", err)
		http.Redirect(w, r, "/?error=invalid-state", http.StatusFound)
		return
	}

	h.DeleteCookie(w, OAuthStateCookie)
	state := r.URL.Query().Get("state")
	if state != oauthCookie.Value {
		h.log.Error("check incoming state matches local state", "error", fmt.Errorf("state mismatch"))
		http.Redirect(w, r, "/?error=invalid-state", http.StatusFound)
		return
	}

	tokens, err := h.oauth2Config.Exchange(r.Context(), code)
	if err != nil {
		h.log.Error("exchanging authorization code for tokens", "error", err)
		http.Redirect(w, r, "/?error=unauthenticated", http.StatusFound)
		return
	}

	rawIDToken, ok := tokens.Extra(IDTokenKey).(string)
	if !ok {
		h.log.Error("id token presence", "error", fmt.Errorf("missing id_token"))
		http.Redirect(w, r, "/?error=unauthenticated", http.StatusFound)
		return
	}

	idToken, err := h.oauth2Config.Verify(r.Context(), rawIDToken)
	if err != nil {
		h.log.Error("verify id_token", "error", err)
		http.Redirect(w, r, "/?error=unauthenticated", http.StatusFound)
		return
	}

	claims := &claims{}
	if err := idToken.Claims(claims); err != nil {
		h.log.Error("parse claims", "error", err)
		http.Redirect(w, r, "/?error=unauthenticated", http.StatusFound)
		return
	}

	u, err := user.GetByEmail(r.Context(), claims.Email)
	if err != nil {
		h.log.Error("get user from db", "error", err)
		http.Redirect(w, r, "/?error=unknown-user", http.StatusFound)
		return
	}

	sess, err := session.Create(r.Context(), u.ID)
	if err != nil {
		h.log.Error("create session", "error", err)
		http.Redirect(w, r, "/?error=unable-to-create-session", http.StatusFound)
		return
	}

	h.SetSessionCookie(w, sess)
	http.Redirect(w, r, frontendURL, http.StatusFound)
}

func (h *handler) Logout(w http.ResponseWriter, r *http.Request) {
	redirectUrl := "/"
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		h.log.Error("logout session", "error", err)
		http.Redirect(w, r, redirectUrl, http.StatusFound)
		return
	}

	sessionID, err := uuid.Parse(cookie.Value)
	if err != nil {
		h.log.Error("parse cookie value as UUID", "error", err)
		http.Redirect(w, r, redirectUrl, http.StatusFound)
		return
	}

	if err := session.Delete(r.Context(), sessionID); err != nil {
		h.log.Error("delete session from database", "error", err)
		http.Redirect(w, r, redirectUrl, http.StatusFound)
		return
	}

	http.Redirect(w, r, redirectUrl, http.StatusFound)
}

func (h *handler) SetSessionCookie(w http.ResponseWriter, session *session.Session) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    session.ID.String(),
		Path:     "/",
		Expires:  session.Expires,
		SameSite: http.SameSiteLaxMode,
		Secure:   true,
		HttpOnly: true,
	})
}

func (h *handler) DeleteCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		SameSite: http.SameSiteLaxMode,
		Secure:   true,
		HttpOnly: true,
	})
}

// isValidRedirectPath checks that the value is a relative path-only URL
// (starts with "/", no scheme, no host, no "//" prefix, no backslashes) to prevent open redirects.
func isValidRedirectPath(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return u.Scheme == "" &&
		u.Host == "" &&
		strings.HasPrefix(u.Path, "/") &&
		!strings.HasPrefix(u.Path, "//") &&
		!strings.ContainsRune(u.Path, '\\')
}
