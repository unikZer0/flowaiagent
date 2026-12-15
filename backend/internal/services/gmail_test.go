package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"
)

type gmailTestConnection struct{ googleTestConnection }

func (r *gmailTestConnection) SaveGmail(ctx context.Context, company, id, label string, value []byte) error {
	return r.SaveGoogle(ctx, company, id, label, value)
}

func (r *gmailTestConnection) GmailCredential(ctx context.Context, company, id string, entitled bool) ([]byte, error) {
	return r.GoogleCredential(ctx, company, id, entitled)
}

func (r *gmailTestConnection) GmailMetadata(ctx context.Context, company, id string) (repositories.DemoConnection, error) {
	_, err := r.GmailCredential(ctx, company, id, true)
	return repositories.DemoConnection{ID: id, Label: "Fixture Gmail", Status: "connected", Provider: "gmail"}, err
}

func TestGmailConsentAndReadTools(t *testing.T) {
	ctx := t.Context()
	member := repositories.DemoMember{ID: "member", Active: true, Entitled: true, Company: repositories.DemoCompany{ID: "tenant"}}
	auth := NewDemoAuth(googleTestMembers{member}, bytes.Repeat([]byte{1}, 32), nil)
	bearer, err := auth.issueToken(member.ID)
	if err != nil {
		t.Fatal(err)
	}
	store := &gmailTestConnection{}
	oauth, err := NewGoogleOAuth(auth, store, nil, bytes.Repeat([]byte{2}, 32), GoogleConfig{
		ClientID: "client", ClientSecret: "secret", RedirectURI: "http://localhost:5180" + GoogleCallbackPath, FrontendOrigin: "http://localhost:5180",
	})
	if err != nil {
		t.Fatal(err)
	}
	oauth.states = googleTestStates{}
	var scope = googleReadScope
	var challenge string
	oauth.client.Transport = googleTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host + req.URL.Path {
		case "oauth2.googleapis.com/token":
			if err := req.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if req.Form.Get("grant_type") == "authorization_code" {
				if req.Form.Get("redirect_uri") != "http://localhost:5180"+GmailCallbackPath || googleHash(req.Form.Get("code_verifier")) != challenge {
					t.Fatal("Gmail exchange did not use its bound callback or PKCE verifier")
				}
				return googleTestResponse(`{"access_token":"demo-access","refresh_token":"demo-refresh","scope":"` + scope + `"}`)
			}
			return googleTestResponse(`{"access_token":"demo-access","scope":"` + gmailFullScope + `"}`)
		case "gmail.googleapis.com/gmail/v1/users/me/profile":
			return googleTestResponse(`{"emailAddress":"fixture@example.invalid"}`)
		case "gmail.googleapis.com/gmail/v1/users/me/messages":
			if req.Method != http.MethodGet || !strings.Contains(req.URL.Query().Get("q"), "after:") || req.URL.Query().Get("maxResults") != "10" {
				t.Fatal("Gmail search did not preserve the requested query or result bound")
			}
			return googleTestResponse(`{"messages":[{"id":"message1","threadId":"thread1"}],"nextPageToken":"more"}`)
		case "gmail.googleapis.com/gmail/v1/users/me/messages/message1":
			if req.Method != http.MethodGet {
				t.Fatal("unexpected Gmail write")
			}
			body := base64.RawURLEncoding.EncodeToString([]byte("Fixture message text"))
			return googleTestResponse(`{"id":"message1","threadId":"thread1","payload":{"mimeType":"text/plain","headers":[{"name":"Subject","value":"Fixture"}],"body":{"data":"` + body + `"}}}`)
		default:
			t.Fatalf("unexpected provider request to %s", req.URL.Host+req.URL.Path)
			return nil, ErrGmailUnavailable
		}
	})
	start := func() GoogleAuthorization {
		authz, err := oauth.Start(ctx, bearer, "gmail", "Work Gmail", GoogleDriveSelection{})
		if err != nil {
			t.Fatal(err)
		}
		target, err := url.Parse(authz.URL)
		if err != nil {
			t.Fatal(err)
		}
		query := target.Query()
		if query.Get("scope") != gmailFullScope || query.Get("redirect_uri") != "http://localhost:5180"+GmailCallbackPath {
			t.Fatal("incorrect Gmail authorization scope or callback")
		}
		challenge = query.Get("code_challenge")
		return authz
	}
	authz := start()
	if _, err := oauth.Callback(ctx, "gmail", authz.State, authz.Browser, "code", false); !errors.Is(err, ErrGmailScope) {
		t.Fatalf("Gmail accepted a Drive-only grant: %v", err)
	}
	scope = gmailFullScope
	authz = start()
	if ok, err := oauth.Callback(ctx, "gmail", authz.State, authz.Browser, "code", false); err != nil || !ok {
		t.Fatalf("Gmail consent failed: %v", err)
	}
	if bytes.Contains(store.encrypted, []byte("demo-refresh")) {
		t.Fatal("refresh token was left in plaintext")
	}
	if _, err := oauth.Callback(ctx, "gmail", authz.State, authz.Browser, "code", false); !errors.Is(err, ErrGoogleState) {
		t.Fatal("replayed callback was accepted")
	}
	for _, toolID := range []string{models.SearchGmailMessages, models.ReadGmailMessage} {
		if _, err := oauth.gmailTool(member.Company.ID, store.id, toolID); err != nil {
			t.Fatalf("ADK rejected the Gmail tool: %v", err)
		}
	}
	listing, err := oauth.searchGmail(ctx, member.Company.ID, store.id, "after:123 before:456")
	if err != nil || len(listing.Messages) != 1 || !listing.HasMore || !strings.HasSuffix(listing.Messages[0].URL, "#all/thread1") {
		t.Fatalf("unexpected Gmail search result: %v", err)
	}
	message, err := oauth.readGmail(ctx, member.Company.ID, store.id, "message1")
	if err != nil || message.Subject != "Fixture" || message.Text != "Fixture message text" {
		t.Fatalf("unexpected Gmail message: %v", err)
	}
	if _, err := oauth.readGmail(ctx, "another-tenant", store.id, "message1"); !errors.Is(err, ErrGmailConnection) {
		t.Fatalf("cross-tenant Gmail read returned %v", err)
	}
	if err := store.Revoke(ctx, member.Company.ID, store.id); err != nil {
		t.Fatal(err)
	}
	if _, err := oauth.readGmail(ctx, member.Company.ID, store.id, "message1"); !errors.Is(err, ErrGmailConnection) {
		t.Fatalf("revoked Gmail read returned %v", err)
	}
}
