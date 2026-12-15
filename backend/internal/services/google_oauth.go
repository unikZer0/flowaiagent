package services

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"flow-ai-workforce/backend/internal/repositories"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	GoogleOAuthStateTTL = 10 * time.Minute
	GoogleCallbackPath  = "/api/v1/connections/oauth/google/callback"
	GmailCallbackPath   = "/api/v1/connections/oauth/gmail/callback"
	gmailFullScope      = "https://mail.google.com/"
	googleReadScope     = "https://www.googleapis.com/auth/drive.readonly"
	googleWriteScope    = "https://www.googleapis.com/auth/drive.file"
)

var (
	ErrGoogleInput         = errors.New("provide provider google and a connection label")
	ErrGoogleDriveAccess   = errors.New("select folder with a valid input folder ID, or all_drive without an input folder ID")
	ErrGoogleState         = errors.New("Google authorization expired or was already used; start a new Google connection")
	ErrGoogleBrowser       = errors.New("Google authorization cookie is missing; start again from localhost in the same browser tab")
	ErrGoogleScope         = errors.New("authorize the required Google Drive read and file permissions")
	ErrGoogleUnavailable   = errors.New("Google could not complete the request")
	ErrGoogleFolder        = errors.New("the configured Google Drive folder is unavailable or lacks permission")
	ErrGoogleWorkerChanged = errors.New("the selected worker changed or has no Google tools; select the worker and try again")
)

type GoogleConfig struct {
	ClientID, ClientSecret, RedirectURI, FrontendOrigin string
	InputFolderID, OutputFolderID                       string
}

type GoogleConnectionStore interface {
	SaveGoogle(context.Context, string, string, string, []byte) error
	SaveGoogleForAgent(context.Context, string, string, string, []byte, string, int64) error
	GoogleCredential(context.Context, string, string, bool) ([]byte, error)
	Revoke(context.Context, string, string) error
}

type gmailConnectionStore interface {
	SaveGmail(context.Context, string, string, string, []byte) error
	GmailCredential(context.Context, string, string, bool) ([]byte, error)
	GmailMetadata(context.Context, string, string) (repositories.DemoConnection, error)
}

type googleStateStore interface {
	Put(context.Context, string, []byte) error
	Take(context.Context, string) ([]byte, error)
}

type GoogleOAuth struct {
	auth   *DemoAuth
	store  GoogleConnectionStore
	states googleStateStore
	config GoogleConfig
	cipher cipher.AEAD
	client *http.Client
}

type redisGoogleStates struct{ client *redis.Client }

func (r redisGoogleStates) Put(ctx context.Context, state string, data []byte) error {
	ok, err := r.client.SetNX(ctx, "oauth:google:"+state, data, GoogleOAuthStateTTL).Result()
	if err == nil && !ok {
		return ErrGoogleState
	}
	return err
}

func (r redisGoogleStates) Take(ctx context.Context, state string) ([]byte, error) {
	value, err := r.client.GetDel(ctx, "oauth:google:"+state).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrGoogleState
	}
	return value, err
}

type googleState struct {
	Member, Company, Label, Verifier string
	Provider                         string
	Selection                        GoogleDriveSelection
}

type GoogleDriveSelection struct {
	Access       string `json:"drive_access"`
	FolderID     string `json:"input_folder_id"`
	AgentID      string `json:"agent_id,omitempty"`
	AgentVersion int64  `json:"agent_version,omitempty"`
}

const (
	googleFolderAccess   = "folder"
	googleAllDriveAccess = "all_drive"
)

type GoogleAuthorization struct{ URL, State, Browser string }

type googleCredential struct {
	RefreshToken, InputFolder, OutputFolder string
	DriveAccess                             string
	SharedGrant                             bool
	CalendarGrant                           bool
}

func (c googleCredential) allDrive() bool { return c.DriveAccess == googleAllDriveAccess }

func NewGoogleOAuth(auth *DemoAuth, store GoogleConnectionStore, cache *redis.Client, key []byte, cfg GoogleConfig) (*GoogleOAuth, error) {
	redirect, err := url.Parse(cfg.RedirectURI)
	if err != nil || !googleWebURL(redirect) || redirect.Path != GoogleCallbackPath || redirect.RawQuery != "" {
		return nil, errors.New("GOOGLE_OAUTH_REDIRECT_URI requires the exact Google callback path and HTTPS or localhost")
	}
	frontend, err := url.Parse(cfg.FrontendOrigin)
	if err != nil || !googleWebURL(frontend) || (frontend.Path != "" && frontend.Path != "/") || frontend.RawQuery != "" {
		return nil, errors.New("FRONTEND_BASE_URL must be a trusted HTTPS or localhost origin")
	}
	if cfg.ClientID == "" || cfg.ClientSecret == "" || (cfg.InputFolderID != "" && !validGoogleID(cfg.InputFolderID)) ||
		(cfg.OutputFolderID != "" && !validGoogleID(cfg.OutputFolderID)) ||
		(cfg.InputFolderID != "" && cfg.InputFolderID == cfg.OutputFolderID) {
		return nil, errors.New("Google OAuth requires client credentials and valid, distinct folder IDs when configured")
	}
	if len(key) != 32 {
		return nil, errors.New("Google OAuth requires a 32-byte credential encryption key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	sealer, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &GoogleOAuth{auth: auth, store: store, states: redisGoogleStates{cache}, config: cfg, cipher: sealer,
		client: newGoogleHTTPClient()}, nil
}

func newGoogleHTTPClient() *http.Client {
	return &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func googleWebURL(u *url.URL) bool {
	return u != nil && u.Host != "" && u.User == nil && u.Fragment == "" && u.Opaque == "" &&
		(u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")))
}

func (g *GoogleOAuth) SecureCookie() bool {
	return strings.HasPrefix(g.config.RedirectURI, "https://")
}

func (g *GoogleOAuth) CallbackOrigin() *url.URL {
	callback, _ := url.Parse(g.config.RedirectURI)
	return &url.URL{Scheme: callback.Scheme, Host: callback.Host}
}

func (g *GoogleOAuth) ReturnURL(provider string, connected bool) string {
	status := "cancelled"
	if connected {
		status = "connected"
	}
	return strings.TrimSuffix(g.config.FrontendOrigin, "/") + "/?" + provider + "=" + status
}

func (g *GoogleOAuth) redirectURI(provider string) string {
	if provider == "gmail" {
		return g.CallbackOrigin().String() + GmailCallbackPath
	}
	return g.config.RedirectURI
}

func (g *GoogleOAuth) Start(ctx context.Context, bearer, provider, label string, selection GoogleDriveSelection) (GoogleAuthorization, error) {
	member, err := g.auth.sessionMember(ctx, bearer, true)
	if err != nil {
		return GoogleAuthorization{}, err
	}
	label = strings.TrimSpace(label)
	if (provider != "google" && provider != "gmail") || label == "" || utf8.RuneCountInString(label) > 200 || strings.ContainsRune(label, 0) {
		return GoogleAuthorization{}, ErrGoogleInput
	}
	scope := googleReadScope + " " + googleWriteScope
	if provider == "gmail" {
		if _, ok := g.store.(gmailConnectionStore); !ok || (selection != GoogleDriveSelection{}) {
			return GoogleAuthorization{}, ErrGoogleInput
		}
		scope = gmailFullScope
	} else {
		selection, err = g.driveSelection(selection)
		if err != nil {
			return GoogleAuthorization{}, err
		}
	}
	state, browser, verifier := googleNonce(), googleNonce(), googleNonce()
	payload, err := json.Marshal(googleState{
		Member: member.ID, Company: member.Company.ID, Label: label,
		Verifier: verifier, Selection: selection, Provider: provider,
	})
	if err != nil {
		return GoogleAuthorization{}, err
	}
	if err := g.states.Put(ctx, googleBrowserState(state, browser), payload); err != nil {
		return GoogleAuthorization{}, err
	}
	params := url.Values{
		"client_id": {g.config.ClientID}, "redirect_uri": {g.redirectURI(provider)},
		"response_type": {"code"}, "scope": {scope},
		"state": {state}, "access_type": {"offline"}, "prompt": {"consent"},
		"code_challenge": {googleHash(verifier)}, "code_challenge_method": {"S256"},
	}
	return GoogleAuthorization{
		URL: "https://accounts.google.com/o/oauth2/v2/auth?" + params.Encode(), State: state, Browser: browser,
	}, nil
}

func (g *GoogleOAuth) driveSelection(selection GoogleDriveSelection) (GoogleDriveSelection, error) {
	if selection.AgentID != "" || selection.AgentVersion != 0 {
		id, err := uuid.Parse(selection.AgentID)
		if selection.Access != googleAllDriveAccess || err != nil || len(selection.AgentID) != 36 || selection.AgentVersion < 1 {
			return GoogleDriveSelection{}, ErrGoogleDriveAccess
		}
		selection.AgentID = id.String()
	}
	switch selection.Access {
	case "", googleFolderAccess:
		selection.Access = googleFolderAccess
		if selection.FolderID == "" {
			selection.FolderID = g.config.InputFolderID
		}
		if !validGoogleID(selection.FolderID) || selection.FolderID == g.config.OutputFolderID {
			return GoogleDriveSelection{}, ErrGoogleDriveAccess
		}
	case googleAllDriveAccess:
		if selection.FolderID != "" {
			return GoogleDriveSelection{}, ErrGoogleDriveAccess
		}
	default:
		return GoogleDriveSelection{}, ErrGoogleDriveAccess
	}
	return selection, nil
}

func (g *GoogleOAuth) Callback(ctx context.Context, provider, state, browser, code string, denied bool) (bool, error) {
	if (provider != "google" && provider != "gmail") || !ValidGoogleOAuthState(state) {
		return false, ErrGoogleState
	}
	if !ValidGoogleOAuthState(browser) {
		return false, ErrGoogleBrowser
	}
	raw, err := g.states.Take(ctx, googleBrowserState(state, browser))
	if err != nil {
		return false, err
	}
	var pending googleState
	if err := json.Unmarshal(raw, &pending); err != nil {
		return false, ErrGoogleState
	}
	if pending.Provider == "" {
		pending.Provider = "google"
	}
	if pending.Provider != provider {
		return false, ErrGoogleState
	}
	member, err := g.auth.activeMember(ctx, pending.Member, true)
	if err != nil {
		return false, err
	}
	if member.Company.ID != pending.Company {
		return false, ErrGoogleState
	}
	if denied {
		return false, nil
	}
	if code == "" || len(code) > 4096 {
		return false, ErrGoogleState
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	token, err := g.token(ctx, url.Values{
		"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {g.redirectURI(provider)}, "code_verifier": {pending.Verifier},
	})
	if err != nil {
		return false, err
	}
	scopes := strings.Fields(token.Scope)
	if provider == "gmail" {
		if token.RefreshToken == "" || !containsGoogleScope(scopes, gmailFullScope) {
			return false, ErrGmailScope
		}
		return g.saveGmail(ctx, pending, token)
	}
	if token.RefreshToken == "" || !containsGoogleScope(scopes, googleReadScope) || !containsGoogleScope(scopes, googleWriteScope) {
		return false, ErrGoogleScope
	}
	selection, err := g.driveSelection(pending.Selection)
	if err != nil {
		return false, err
	}
	output, err := g.prepareFolders(ctx, token.AccessToken, selection.FolderID)
	if err != nil {
		var diagnostic GoogleFolderAccess
		if errors.As(err, &diagnostic) {
			diagnostic.GoogleAccount = g.account(ctx, token.AccessToken)
			return false, diagnostic
		}
		return false, err
	}
	id := uuid.NewString()
	data, err := json.Marshal(googleCredential{
		RefreshToken: token.RefreshToken, InputFolder: selection.FolderID, OutputFolder: output, DriveAccess: selection.Access,
	})
	if err != nil {
		return false, err
	}
	defer clear(data)
	sealed := g.cipher.Seal(nil, nil, data, googleAAD(pending.Company, id))
	if selection.AgentID != "" {
		err := g.store.SaveGoogleForAgent(ctx, pending.Company, id, pending.Label, sealed, selection.AgentID, selection.AgentVersion)
		if errors.Is(err, repositories.ErrAgentVersion) {
			return false, ErrGoogleWorkerChanged
		}
		return err == nil, err
	}
	if err := g.store.SaveGoogle(ctx, pending.Company, id, pending.Label, sealed); err != nil {
		return false, err
	}
	return true, nil
}

func (g *GoogleOAuth) getCredential(ctx context.Context, company, id string, entitled bool) (googleCredential, error) {
	var result googleCredential
	sealed, err := g.store.GoogleCredential(ctx, company, id, entitled)
	if err != nil {
		return result, err
	}
	data, err := g.cipher.Open(nil, nil, sealed, googleAAD(company, id))
	if err != nil {
		return result, err
	}
	defer clear(data)
	err = json.Unmarshal(data, &result)
	return result, err
}

// DriveAccess reports the saved read boundary without returning credentials.
func (g *GoogleOAuth) DriveAccess(ctx context.Context, company, id string) (string, error) {
	access, _, err := g.WorkerGoogleAccess(ctx, company, id)
	return access, err
}

func (g *GoogleOAuth) WorkerGoogleAccess(ctx context.Context, company, id string) (string, bool, error) {
	credential, err := g.getCredential(ctx, company, id, false)
	if err != nil {
		return "", false, err
	}
	access := googleFolderAccess
	if credential.allDrive() {
		access = googleAllDriveAccess
	}
	return access, credential.SharedGrant && credential.CalendarGrant, nil
}

func (g *GoogleOAuth) Revoke(ctx context.Context, company, id string) error {
	credential, err := g.getCredential(ctx, company, id, false)
	if err != nil {
		// Repeated revocations remain idempotent at the storage layer.
		return g.store.Revoke(ctx, company, id)
	}
	if err := g.store.Revoke(ctx, company, id); err != nil {
		return err
	}
	if credential.SharedGrant {
		return nil
	}
	form := url.Values{"token": {credential.RefreshToken}}
	_, err = g.request(ctx, http.MethodPost, "https://oauth2.googleapis.com/revoke", "", "application/x-www-form-urlencoded",
		strings.NewReader(form.Encode()), 8192)
	var response googleHTTPError
	if errors.As(err, &response) && response.status == http.StatusBadRequest {
		return nil
	}
	return err
}

func googleAAD(company, id string) []byte { return []byte("google:" + company + ":" + id) }

func ValidGoogleOAuthState(value string) bool { return len(value) == 43 && validGoogleID(value) }

func googleBrowserState(state, browser string) string { return state + ":" + googleHash(browser) }

func googleNonce() string {
	var random [32]byte
	rand.Read(random[:])
	return base64.RawURLEncoding.EncodeToString(random[:])
}

func googleHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func containsGoogleScope(scopes []string, target string) bool {
	for _, scope := range scopes {
		if scope == target {
			return true
		}
	}
	return false
}
