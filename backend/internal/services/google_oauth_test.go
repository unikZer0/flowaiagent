package services

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"flow-ai-workforce/backend/internal/repositories"
	"github.com/golang-jwt/jwt/v5"
)

type googleTestMembers struct{ member repositories.DemoMember }

func (r googleTestMembers) ByEmail(context.Context, string) (repositories.DemoMember, error) {
	return r.member, nil
}

func (r googleTestMembers) ByID(context.Context, string) (repositories.DemoMember, error) {
	return r.member, nil
}

type googleTestStates map[string][]byte

func (r googleTestStates) Put(_ context.Context, key string, value []byte) error {
	r[key] = value
	return nil
}

func (r googleTestStates) Take(_ context.Context, key string) ([]byte, error) {
	value, ok := r[key]
	delete(r, key)
	if !ok {
		return nil, ErrGoogleState
	}
	return value, nil
}

type googleTestConnection struct {
	id, company string
	encrypted   []byte
}

func (r *googleTestConnection) SaveGoogle(_ context.Context, company, id, _ string, value []byte) error {
	r.id, r.company, r.encrypted = id, company, value
	return nil
}

func (r *googleTestConnection) SaveGoogleForAgent(ctx context.Context, company, id, label string, value []byte, _ string, _ int64) error {
	return r.SaveGoogle(ctx, company, id, label, value)
}

func (r *googleTestConnection) GoogleCredential(_ context.Context, company, id string, _ bool) ([]byte, error) {
	if id != r.id || company != r.company || r.encrypted == nil {
		return nil, repositories.ErrConnectionNotFound
	}
	return r.encrypted, nil
}

func (r *googleTestConnection) Revoke(context.Context, string, string) error {
	r.encrypted = nil
	return nil
}

type googleTransport func(*http.Request) (*http.Response, error)

func (f googleTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func googleTestResponse(body string) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
}

func TestGoogleFolderSetupReportsFailureStage(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"input missing", 404, `{"error":{"message":"private test detail"}}`, ErrGoogleInputFolder},
		{"Drive API disabled", 403, `{"error":{"details":[{"reason":"SERVICE_DISABLED"}]}}`, ErrGoogleDriveDisabled},
		{"quota or outage", 503, `{}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := GoogleOAuth{
				config: GoogleConfig{InputFolderID: "input"},
				client: &http.Client{Transport: googleTransport(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
				})},
			}
			_, err := svc.prepareFolders(t.Context(), "test", "input")
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("wanted %v, got %v", tc.want, err)
			}
			if tc.want == nil && !IsGoogleProviderError(err) {
				t.Fatalf("wanted a provider failure, got %v", err)
			}
		})
	}
}

func TestGoogleOAuthAndScopedTools(t *testing.T) {
	ctx := t.Context()
	member := repositories.DemoMember{ID: "fixture-member", Active: true, Entitled: true,
		Company: repositories.DemoCompany{ID: "fixture-company"}}
	auth := NewDemoAuth(googleTestMembers{member}, bytes.Repeat([]byte{1}, 32), nil)
	// A signed demo token goes through the same member lookup as the normal login.
	bearer, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer: demoIssuer, Subject: member.ID, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}).SignedString(auth.key)
	if err != nil {
		t.Fatal(err)
	}
	store := &googleTestConnection{}
	svc, err := NewGoogleOAuth(auth, store, nil, bytes.Repeat([]byte{2}, 32), GoogleConfig{
		ClientID: "fixture-client", ClientSecret: "fixture-secret", RedirectURI: "http://localhost:5180" + GoogleCallbackPath,
		FrontendOrigin: "http://localhost:5180", InputFolderID: "input", OutputFolderID: "output",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.states = googleTestStates{}
	var challenge string
	var exchanged, wrote, readOutside, denyFolder, allDrive bool
	svc.client.Transport = googleTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host + req.URL.Path {
		case "oauth2.googleapis.com/token":
			if err := req.ParseForm(); err != nil {
				return nil, err
			}
			if req.Form.Get("grant_type") == "authorization_code" {
				exchanged = true
				if googleHash(req.Form.Get("code_verifier")) != challenge {
					t.Error("PKCE verifier did not match the authorization challenge")
				}
				return googleTestResponse(`{"access_token":"access-fixture","refresh_token":"refresh-fixture","scope":"` + googleReadScope + " " + googleWriteScope + `"}`)
			}
			return googleTestResponse(`{"access_token":"access-fixture"}`)
		case "oauth2.googleapis.com/revoke":
			return googleTestResponse(`{}`)
		case "www.googleapis.com/drive/v3/files/input":
			if allDrive {
				t.Error("all_drive requested a specific input folder")
			}
			if req.URL.Query().Get("supportsAllDrives") != "true" {
				t.Error("folder metadata request omitted Shared Drive support")
			}
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		case "www.googleapis.com/drive/v3/drives/input":
			if req.URL.Query().Has("useDomainAdminAccess") {
				t.Error("Shared Drive lookup requested administrator access")
			}
			if denyFolder {
				return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader(
					`{"error":{"errors":[{"reason":"teamDriveMembershipRequired"}],"message":"private provider message"}}`))}, nil
			}
			return googleTestResponse(`{"id":"input","capabilities":{"canListChildren":true}}`)
		case "www.googleapis.com/drive/v3/about":
			return googleTestResponse(`{"user":{"emailAddress":"consent@example.invalid"}}`)
		case "www.googleapis.com/drive/v3/files/output":
			return googleTestResponse(`{"id":"output","mimeType":"` + googleFolder + `","ownedByMe":true,"isAppAuthorized":true,"capabilities":{"canAddChildren":true}}`)
		case "www.googleapis.com/drive/v3/files":
			if req.Method == http.MethodPost {
				return googleTestResponse(`{"id":"report"}`)
			}
			if allDrive {
				if q := req.URL.Query(); q.Get("corpora") != "allDrives" || strings.Contains(q.Get("q"), "in parents") {
					t.Error("all_drive search was still scoped to a parent")
				}
				return googleTestResponse(`{"files":[{"id":"outside","mimeType":"text/plain","parents":["other"]}]}`)
			}
			if !strings.Contains(req.URL.Query().Get("q"), "'input' in parents") {
				t.Error("search request omitted the authorized parent")
			}
			if q := req.URL.Query(); q.Get("corpora") != "drive" || q.Get("driveId") != "input" ||
				q.Get("supportsAllDrives") != "true" || q.Get("includeItemsFromAllDrives") != "true" {
				t.Error("search request did not target the authorized Shared Drive")
			}
			return googleTestResponse(`{"files":[{"id":"source","name":"Source","mimeType":"` + googleDocument + `","parents":["input"]},{"id":"outside","mimeType":"text/plain","parents":["other"]}]}`)
		case "www.googleapis.com/drive/v3/files/outside":
			if req.URL.Query().Get("alt") == "media" {
				readOutside = true
				return googleTestResponse("Outside folder content")
			}
			return googleTestResponse(`{"id":"outside","mimeType":"text/plain","parents":["other"]}`)
		case "www.googleapis.com/drive/v3/files/shortcut":
			return googleTestResponse(`{"id":"shortcut","mimeType":"application/vnd.google-apps.shortcut","parents":["input"]}`)
		case "www.googleapis.com/drive/v3/files/source":
			return googleTestResponse(`{"id":"source","mimeType":"` + googleDocument + `","parents":["input"]}`)
		case "www.googleapis.com/drive/v3/files/source/export":
			return googleTestResponse("One decision")
		case "www.googleapis.com/drive/v3/files/report":
			return googleTestResponse(`{"id":"report","mimeType":"` + googleDocument + `","ownedByMe":true,"parents":["output"]}`)
		case "docs.googleapis.com/v1/documents/report":
			if strings.Contains(req.URL.Query().Get("fields"), "body(") {
				return googleTestResponse(`{"documentId":"report","body":{"content":[{"sectionBreak":{}},{"paragraph":{"elements":[{"textRun":{"content":"เมนู\tMenu\n"}}]}},{"paragraph":{"elements":[{"textRun":{"content":"Report "}},{"textRun":{"content":"body\n"}}]}}]}}`)
			}
			return googleTestResponse(`{"documentId":"report","revisionId":"revision-1"}`)
		case "docs.googleapis.com/v1/documents/report:batchUpdate":
			wrote = true
			return googleTestResponse(`{}`)
		case "docs.googleapis.com/v1/documents/source":
			return googleTestResponse(`{"documentId":"source","revisionId":"revision-2"}`)
		default:
			t.Fatalf("unexpected Google request %s %s", req.Method, req.URL.Path)
			return nil, ErrGoogleUnavailable
		}
	})

	start := func(selection GoogleDriveSelection) (string, string) {
		t.Helper()
		authorization, err := svc.Start(ctx, bearer, "google", "Fixture", selection)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := url.Parse(authorization.URL)
		if err != nil {
			t.Fatal(err)
		}
		challenge = parsed.Query().Get("code_challenge")
		return parsed.Query().Get("state"), authorization.Browser
	}
	state, browser := start(GoogleDriveSelection{})
	if _, err := svc.Callback(ctx, "google", state, googleNonce(), "code", false); !errors.Is(err, ErrGoogleState) || exchanged {
		t.Fatal("wrong browser reached the token exchange")
	}
	if ok, err := svc.Callback(ctx, "google", state, browser, "code", false); err != nil || !ok || store.id == "" ||
		bytes.Contains(store.encrypted, []byte("refresh-fixture")) {
		t.Fatalf("OAuth completion or encrypted persistence failed: %v", err)
	}
	if _, err := svc.Callback(ctx, "google", state, browser, "code", false); !errors.Is(err, ErrGoogleState) {
		t.Fatal("callback replay was accepted")
	}
	tools := svc.Tools(member.Company.ID, store.id)
	if native, err := tools.NativeTools([]string{searchDriveFiles, readDriveFile, createGoogleDocument, prepareGoogleUpdate}); err != nil || len(native) != 4 {
		t.Fatalf("registering native tools failed: %v", err)
	}
	list, err := tools.Search(ctx, "")
	if err != nil || len(list) != 1 || list[0].ID != "source" || list[0].URL != "https://docs.google.com/document/d/source/edit" {
		t.Fatalf("search returned an unexpected result: %v", err)
	}
	for _, id := range []string{"outside", "shortcut"} {
		if _, err := tools.Read(ctx, id); !errors.Is(err, ErrGoogleFile) || readOutside {
			t.Fatalf("unsafe file was not denied: %s (%v)", id, err)
		}
	}
	if text, err := tools.Read(ctx, "source"); err != nil || text != "One decision" {
		t.Fatalf("source read failed: %v", err)
	}
	if report, err := tools.CreateDocument(ctx, "Report", "เมนู\tMenu\nReport body"); err != nil || report.ID != "report" || !wrote {
		t.Fatalf("verified report creation failed: %v", err)
	}
	if proposal, err := tools.PrepareUpdate(ctx, "source", "One decision", "Two decisions"); err != nil || proposal.RevisionID != "revision-2" {
		t.Fatalf("revision-bound proposal failed: %v", err)
	}
	if err := svc.Revoke(ctx, member.Company.ID, store.id); err != nil {
		t.Fatal(err)
	}
	if _, err := tools.Read(ctx, "source"); !errors.Is(err, repositories.ErrConnectionNotFound) {
		t.Fatal("revoked connection remained usable")
	}
	denyFolder = true
	state, browser = start(GoogleDriveSelection{})
	var denial GoogleFolderAccess
	if _, err := svc.Callback(ctx, "google", state, browser, "code", false); !errors.As(err, &denial) ||
		denial.GoogleAccount != "consent@example.invalid" || denial.FileStatus != 404 ||
		denial.SharedDriveStatus != 403 || denial.SharedDriveReason != "teamDriveMembershipRequired" {
		t.Fatalf("folder denial did not report the consenting account and safe provider reasons: %+v", denial)
	}

	allDrive = true
	if _, err := svc.Start(ctx, bearer, "google", "Fixture", GoogleDriveSelection{Access: "all_drive", FolderID: "input"}); !errors.Is(err, ErrGoogleDriveAccess) {
		t.Fatal("all_drive silently accepted a conflicting folder")
	}
	svc.config.InputFolderID = ""
	if _, err := svc.Start(ctx, bearer, "google", "Fixture", GoogleDriveSelection{}); !errors.Is(err, ErrGoogleDriveAccess) {
		t.Fatal("missing folder silently gave broad access")
	}
	state, browser = start(GoogleDriveSelection{Access: "all_drive"})
	if ok, err := svc.Callback(ctx, "google", state, browser, "code", false); err != nil || !ok {
		t.Fatalf("all_drive authorization required an input folder: %v", err)
	}
	broad := svc.Tools(member.Company.ID, store.id)
	if list, err := broad.Search(ctx, ""); err != nil || len(list) != 1 || list[0].ID != "outside" {
		t.Fatalf("all_drive search failed: %v", err)
	}
	if text, err := broad.Read(ctx, "outside"); err != nil || text != "Outside folder content" {
		t.Fatalf("all_drive read failed: %v", err)
	}
}
