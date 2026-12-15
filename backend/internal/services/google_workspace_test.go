package services

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"
	"slices"
)

type workspaceTestStore struct {
	googleTestConnection
	gmailID        string
	gmailEncrypted []byte
	grants         []string
}

func (r *workspaceTestStore) SaveGoogleWorkspace(ctx context.Context, company, driveID, gmailID string, drive, gmail []byte, grants []string) (string, error) {
	r.gmailID, r.gmailEncrypted = gmailID, gmail
	r.grants = slices.Clone(grants)
	return "worker", r.SaveGoogle(ctx, company, driveID, "Workspace Drive", drive)
}

func TestGoogleWorkspaceStoresBothGrantsFromOneConsent(t *testing.T) {
	ctx := t.Context()
	store := &workspaceTestStore{}
	oauth, err := NewGoogleOAuth(nil, store, nil, bytes.Repeat([]byte{1}, 32), GoogleConfig{
		ClientID: "client", ClientSecret: "secret", RedirectURI: "http://localhost:5180" + GoogleCallbackPath, FrontendOrigin: "http://localhost:5180",
	})
	if err != nil {
		t.Fatal(err)
	}
	folderCreates := 0
	oauth.client.Transport = googleTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host + req.URL.Path {
		case "gmail.googleapis.com/gmail/v1/users/me/profile":
			return googleTestResponse(`{"emailAddress":"verified@example.invalid"}`)
		case "www.googleapis.com/drive/v3/files":
			if req.Method != http.MethodPost {
				t.Fatalf("unexpected Drive request: %s", req.Method)
			}
			folderCreates++
			return googleTestResponse(`{"id":"folder"}`)
		case "www.googleapis.com/drive/v3/files/folder":
			return googleTestResponse(`{"id":"folder","mimeType":"` + googleFolder + `","ownedByMe":true,"isAppAuthorized":true,"capabilities":{"canAddChildren":true}}`)
		default:
			t.Fatalf("unexpected provider path: %s", req.URL.Path)
			return nil, ErrGoogleUnavailable
		}
	})
	token := googleToken{AccessToken: "access", RefreshToken: "shared-refresh", Scope: googleReadScope + " " + googleWriteScope}
	if _, err := oauth.saveWorkspace(ctx, "tenant", "subject", "verified@example.invalid", token); !errors.Is(err, ErrGmailScope) {
		t.Fatalf("partial consent returned %v", err)
	}
	token.Scope = workspaceScopes
	if _, err := oauth.saveWorkspace(ctx, "tenant", "subject", "other@example.invalid", token); !errors.Is(err, ErrDemoUnauthorized) {
		t.Fatalf("unexpected Gmail mailbox was accepted: %v", err)
	}
	pair, err := oauth.saveWorkspace(ctx, "tenant", "subject", "verified@example.invalid", token)
	if err != nil {
		t.Fatal(err)
	}
	if pair.DriveID == pair.GmailID || pair.WorkerID != "worker" || store.gmailID != pair.GmailID || len(store.gmailEncrypted) == 0 || bytes.Contains(store.gmailEncrypted, []byte(token.RefreshToken)) {
		t.Fatal("Workspace consent did not create two separately encrypted connection records")
	}
	credential, err := oauth.getCredential(ctx, "tenant", pair.DriveID, true)
	if err != nil || !credential.allDrive() || !credential.SharedGrant || !credential.CalendarGrant || !pair.CalendarEnabled || !slices.Contains(store.grants, models.CreateCalendarEvent) || credential.OutputFolder != "folder" {
		t.Fatalf("unexpected Drive credential: %v", err)
	}
	again, err := oauth.saveWorkspace(ctx, "tenant", "subject", "verified@example.invalid", token)
	if err != nil || *again != *pair || folderCreates != 1 {
		t.Fatalf("re-consent did not reuse the connection pair and report folder: %v", err)
	}
	token.Scope = "openid email " + googleReadScope + " " + googleWriteScope + " " + gmailFullScope
	partial, err := oauth.saveWorkspace(ctx, "tenant", "subject", "verified@example.invalid", token)
	if err != nil || partial.CalendarEnabled || slices.Contains(store.grants, models.CreateCalendarEvent) {
		t.Fatal("declining Calendar should preserve Drive and Gmail without granting Calendar")
	}
	if err := oauth.Revoke(ctx, "tenant", pair.DriveID); err != nil {
		t.Fatal(err)
	}
	if _, err := oauth.getCredential(ctx, "tenant", pair.DriveID, true); !errors.Is(err, repositories.ErrConnectionNotFound) || len(store.gmailEncrypted) == 0 {
		t.Fatalf("disconnecting Drive did not leave the Gmail record intact: %v", err)
	}
}
