package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const GoogleSignInCallback = "/api/v1/auth/google/callback"
const GoogleSignInExchangeTTL = time.Minute

type GoogleSignIn struct {
	auth                            *DemoAuth
	cache                           *redis.Client
	transport                       *GoogleOAuth
	allowedEmail, demoEmail, origin string
	workspace                       *GoogleOAuth
}

type OAuthSession struct {
	AccessToken string                `json:"access_token"`
	TokenType   string                `json:"token_type"`
	ExpiresIn   int                   `json:"expires_in"`
	Workspace   *WorkspaceConnections `json:"google_workspace,omitempty"`
}

func oauthSession(token string) OAuthSession {
	return OAuthSession{AccessToken: token, TokenType: "Bearer", ExpiresIn: int(DemoTokenLifetime.Seconds())}
}

func (s *GoogleSignIn) EnableWorkspace(google *GoogleOAuth) { s.workspace = google }
func (s *GoogleSignIn) StartURL() string                    { return s.origin + "/api/v1/auth/google/start" }

func NewGoogleSignIn(auth *DemoAuth, cache *redis.Client, cfg GoogleConfig, allowedEmail, demoEmail string) (*GoogleSignIn, error) {
	origin, err := url.Parse(cfg.FrontendOrigin)
	if err != nil || !googleWebURL(origin) || (origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" {
		return nil, errors.New("FRONTEND_BASE_URL must be a trusted HTTPS or localhost origin for Google sign-in")
	}
	allowedEmail = strings.ToLower(strings.TrimSpace(allowedEmail))
	address, err := mail.ParseAddress(allowedEmail)
	if err != nil || address.Address != allowedEmail || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("Google sign-in requires an allowed email and Google OAuth client credentials")
	}
	base := strings.TrimSuffix(cfg.FrontendOrigin, "/")
	cfg.RedirectURI = base + GoogleSignInCallback
	return &GoogleSignIn{auth: auth, cache: cache, transport: &GoogleOAuth{config: cfg, client: newGoogleHTTPClient()},
		allowedEmail: allowedEmail, demoEmail: demoEmail, origin: base}, nil
}

func (s *GoogleSignIn) SecureCookie() bool             { return strings.HasPrefix(s.origin, "https://") }
func (s *GoogleSignIn) ReturnURL(status string) string { return s.origin + "/?login=" + status }

func (s *GoogleSignIn) Start(ctx context.Context) (GoogleAuthorization, error) {
	return s.start(ctx, false)
}

func (s *GoogleSignIn) StartWorkspace(ctx context.Context) (GoogleAuthorization, error) {
	if s.workspace == nil {
		return GoogleAuthorization{}, ErrGoogleUnavailable
	}
	return s.start(ctx, true)
}

func (s *GoogleSignIn) start(ctx context.Context, workspace bool) (GoogleAuthorization, error) {
	state, browser, verifier := googleNonce(), googleNonce(), googleNonce()
	key := "flow:login:google:state:" + googleBrowserState(state, browser)
	value := verifier
	if workspace {
		value = "workspace." + verifier
	}
	if err := s.cache.Set(ctx, key, value, GoogleOAuthStateTTL).Err(); err != nil {
		return GoogleAuthorization{}, err
	}
	cfg := s.transport.config
	query := url.Values{
		"client_id": {cfg.ClientID}, "redirect_uri": {cfg.RedirectURI},
		"scope": {"openid email"}, "response_type": {"code"}, "state": {state},
		"prompt": {"select_account"}, "code_challenge_method": {"S256"}, "code_challenge": {googleHash(verifier)},
	}
	if workspace {
		query.Set("scope", workspaceScopes)
		query.Set("access_type", "offline")
		query.Set("prompt", "consent select_account")
	}
	return GoogleAuthorization{URL: "https://accounts.google.com/o/oauth2/v2/auth?" + query.Encode(), State: state, Browser: browser}, nil
}

type googleSignInIdentity struct {
	Subject      string `json:"sub"`
	Email        string `json:"email"`
	Verified     bool   `json:"email_verified"`
	HostedDomain string `json:"hd"`
}

func (s *GoogleSignIn) permits(identity googleSignInIdentity) bool {
	email := strings.ToLower(strings.TrimSpace(identity.Email))
	return identity.Subject != "" && identity.Verified && email == s.allowedEmail &&
		(strings.HasSuffix(email, "@gmail.com") || identity.HostedDomain != "")
}

func (s *GoogleSignIn) Callback(ctx context.Context, state, browser, code string) (string, error) {
	if !ValidGoogleOAuthState(state) || !ValidGoogleOAuthState(browser) {
		return "", ErrGoogleState
	}
	key := "flow:login:google:state:" + googleBrowserState(state, browser)
	verifier, err := s.cache.GetDel(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrGoogleState
	}
	if err != nil {
		return "", err
	}
	if code == "" || len(code) > 4096 {
		return "", ErrDemoUnauthorized
	}
	verifier, workspace := strings.CutPrefix(verifier, "workspace.")
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	token, err := s.transport.token(ctx, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier},
		"redirect_uri": {s.transport.config.RedirectURI},
	})
	if err != nil {
		return "", err
	}
	var identity googleSignInIdentity
	if err := s.transport.googleJSON(ctx, http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo",
		token.AccessToken, nil, &identity); err != nil {
		return "", err
	}
	if !s.permits(identity) {
		return "", ErrDemoUnauthorized
	}
	member, err := s.auth.store.ByEmail(ctx, s.demoEmail)
	if err != nil || !member.Active {
		return "", ErrDemoUnauthorized
	}
	grant := googleSignInTicketPayload{Member: member.ID}
	if workspace {
		if s.workspace == nil || !member.Entitled {
			return "", ErrDemoForbidden
		}
		grant.Workspace, err = s.workspace.saveWorkspace(ctx, member.Company.ID, identity.Subject, identity.Email, token)
		if err != nil {
			return "", err
		}
	}
	payload, err := json.Marshal(grant)
	if err != nil {
		return "", err
	}
	ticket := googleNonce()
	if err := s.cache.Set(ctx, "flow:login:google:ticket:"+googleHash(ticket), payload, GoogleSignInExchangeTTL).Err(); err != nil {
		return "", err
	}
	return ticket, nil
}

type googleSignInTicketPayload struct {
	Member    string
	Workspace *WorkspaceConnections
}

func (s *GoogleSignIn) Exchange(ctx context.Context, ticket string) (OAuthSession, error) {
	if !ValidGoogleOAuthState(ticket) {
		return OAuthSession{}, ErrDemoUnauthorized
	}
	raw, err := s.cache.GetDel(ctx, "flow:login:google:ticket:"+googleHash(ticket)).Bytes()
	if errors.Is(err, redis.Nil) {
		return OAuthSession{}, ErrDemoUnauthorized
	}
	if err != nil {
		return OAuthSession{}, err
	}
	var grant googleSignInTicketPayload
	if err := json.Unmarshal(raw, &grant); err != nil || grant.Member == "" {
		return OAuthSession{}, ErrDemoUnauthorized
	}
	if _, err := s.auth.activeMember(ctx, grant.Member, false); err != nil {
		return OAuthSession{}, err
	}
	token, err := s.auth.issueToken(grant.Member)
	if err != nil {
		return OAuthSession{}, err
	}
	session := oauthSession(token)
	session.Workspace = grant.Workspace
	return session, nil
}
