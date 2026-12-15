package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"flow-ai-workforce/backend/internal/repositories"

	"github.com/redis/go-redis/v9"
)

const LineSignInCallback = "/api/v1/auth/line/callback"
const lineLoginIssuer = "https://access.line.me"

type LineSignIn struct {
	auth                                *DemoAuth
	cache                               *redis.Client
	client                              *http.Client
	identities                          repositories.DemoAuth
	origin, channelID, secret, timezone string
	entitled                            bool
}

func NewLineSignIn(auth *DemoAuth, cache *redis.Client, identities repositories.DemoAuth, origin, channelID, secret, timezone string, entitled bool) (*LineSignIn, error) {
	parsed, err := url.Parse(origin)
	if err != nil || !googleWebURL(parsed) || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.ForceQuery {
		return nil, errors.New("LINE_LOGIN_ORIGIN must be a trusted HTTPS or localhost origin")
	}
	if channelID == "" || strings.Trim(channelID, "0123456789") != "" || secret == "" {
		return nil, errors.New("LINE Login requires a channel ID and channel secret")
	}
	return &LineSignIn{auth: auth, cache: cache, client: newGoogleHTTPClient(), origin: strings.TrimSuffix(origin, "/"), channelID: channelID,
		secret: secret, identities: identities, timezone: timezone, entitled: entitled}, nil
}

func (s *LineSignIn) SecureCookie() bool             { return strings.HasPrefix(s.origin, "https://") }
func (s *LineSignIn) ReturnURL(status string) string { return s.origin + "/?login=" + status }
func (s *LineSignIn) StartURL() string               { return s.origin + "/api/v1/auth/line/start" }

func (s *LineSignIn) Start(ctx context.Context) (GoogleAuthorization, error) {
	state, browser, verifier, nonce := googleNonce(), googleNonce(), googleNonce(), googleNonce()
	key := "flow:login:line:state:" + googleBrowserState(state, browser)
	if err := s.cache.Set(ctx, key, verifier+"."+nonce, GoogleOAuthStateTTL).Err(); err != nil {
		return GoogleAuthorization{}, err
	}
	params := url.Values{
		"response_type": {"code"}, "client_id": {s.channelID}, "redirect_uri": {s.origin + LineSignInCallback},
		"state": {state}, "nonce": {nonce}, "scope": {"openid profile"},
		"code_challenge": {googleHash(verifier)}, "code_challenge_method": {"S256"},
	}
	return GoogleAuthorization{URL: lineLoginIssuer + "/oauth2/v2.1/authorize?" + params.Encode(), State: state, Browser: browser}, nil
}

type lineSignInIdentity struct {
	Issuer   string `json:"iss"`
	Subject  string `json:"sub"`
	Audience string `json:"aud"`
	Nonce    string `json:"nonce"`
	Expires  int64  `json:"exp"`
}

func (s *LineSignIn) permits(identity lineSignInIdentity, nonce string, now time.Time) bool {
	return identity.Issuer == lineLoginIssuer && validLineUser(identity.Subject) && identity.Audience == s.channelID &&
		identity.Nonce == nonce && nonce != "" && identity.Expires > now.Unix()
}

func (s *LineSignIn) Callback(ctx context.Context, state, browser, code string) (string, error) {
	if !ValidGoogleOAuthState(state) || !ValidGoogleOAuthState(browser) {
		return "", ErrDemoUnauthorized
	}
	key := "flow:login:line:state:" + googleBrowserState(state, browser)
	binding, err := s.cache.GetDel(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrDemoUnauthorized
	}
	if err != nil {
		return "", err
	}
	verifier, nonce, ok := strings.Cut(binding, ".")
	if !ok || code == "" || len(code) > 4096 {
		return "", ErrDemoUnauthorized
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var token struct {
		IDToken string `json:"id_token"`
	}
	if err := s.post(ctx, "token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {s.origin + LineSignInCallback},
		"client_id": {s.channelID}, "client_secret": {s.secret}, "code_verifier": {verifier},
	}, &token); err != nil {
		return "", err
	}
	if token.IDToken == "" {
		return "", ErrDemoUnauthorized
	}
	var identity lineSignInIdentity
	if err := s.post(ctx, "verify", url.Values{"id_token": {token.IDToken}, "client_id": {s.channelID}, "nonce": {nonce}}, &identity); err != nil {
		return "", err
	}
	if !s.permits(identity, nonce, time.Now()) {
		return "", ErrDemoUnauthorized
	}
	member, err := s.identities.ProvisionLineIdentity(ctx, s.channelID, identity.Subject, s.timezone, s.entitled)
	if err != nil {
		return "", err
	}
	if !member.Active {
		return "", ErrDemoUnauthorized
	}
	ticket := googleNonce()
	if err := s.cache.Set(ctx, "flow:login:line:ticket:"+googleHash(ticket), member.ID, GoogleSignInExchangeTTL).Err(); err != nil {
		return "", err
	}
	return ticket, nil
}

func (s *LineSignIn) Exchange(ctx context.Context, ticket string) (OAuthSession, error) {
	if !ValidGoogleOAuthState(ticket) {
		return OAuthSession{}, ErrDemoUnauthorized
	}
	member, err := s.cache.GetDel(ctx, "flow:login:line:ticket:"+googleHash(ticket)).Result()
	if errors.Is(err, redis.Nil) {
		return OAuthSession{}, ErrDemoUnauthorized
	}
	if err != nil {
		return OAuthSession{}, err
	}
	if _, err := s.auth.activeMember(ctx, member, false); err != nil {
		return OAuthSession{}, err
	}
	token, err := s.auth.issueToken(member)
	if err != nil {
		return OAuthSession{}, err
	}
	return oauthSession(token), nil
}

func (s *LineSignIn) post(ctx context.Context, endpoint string, values url.Values, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.line.me/oauth2/v2.1/"+endpoint, strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ErrDemoUnauthorized
	}
	return json.NewDecoder(io.LimitReader(response.Body, 32<<10)).Decode(result)
}
