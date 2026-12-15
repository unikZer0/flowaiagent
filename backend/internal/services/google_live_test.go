package services

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"flow-ai-workforce/backend/internal/repositories"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGoogleDriveLive(t *testing.T) {
	connectionID := os.Getenv("GOOGLE_DRIVE_TEST_CONNECTION_ID")
	dsn := os.Getenv("DEMO_AGENTS_TEST_DATABASE_URL")
	if connectionID == "" || dsn == "" {
		t.Skip("set GOOGLE_DRIVE_TEST_CONNECTION_ID and DEMO_AGENTS_TEST_DATABASE_URL for the live Drive test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 75*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("could not connect to demo PostgreSQL (%T)", err)
	}
	defer db.Close()
	email := os.Getenv("DEMO_LOGIN_EMAIL")
	members := repositories.DemoAuth{DB: db, Email: email}
	member, err := members.ByEmail(ctx, email)
	if err != nil || !member.Active || !member.Entitled {
		t.Fatal("the configured demo member could not be verified")
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("CREDENTIAL_ENCRYPTION_KEY_B64"))
	if err != nil {
		t.Fatal("credential encryption key is invalid")
	}
	defer clear(key)
	oauth, err := NewGoogleOAuth(nil, repositories.DemoConnections{DB: db}, nil, key, GoogleConfig{
		ClientID: os.Getenv("GOOGLE_OAUTH_CLIENT_ID"), ClientSecret: os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET"),
		RedirectURI: os.Getenv("GOOGLE_OAUTH_REDIRECT_URI"), FrontendOrigin: os.Getenv("FRONTEND_BASE_URL"),
	})
	if err != nil {
		t.Fatal(err)
	}
	tools := oauth.Tools(member.Company.ID, connectionID)
	scope, err := oauth.getCredential(ctx, member.Company.ID, connectionID, true)
	if err != nil {
		t.Fatalf("could not load the live Google connection (%T)", err)
	}
	if os.Getenv("GOOGLE_DRIVE_TEST_INPUT_ONLY") == "true" {
		files, err := tools.Search(ctx, "")
		if err != nil {
			t.Fatalf("list recent eligible input files: %v", err)
		}
		t.Logf("Eligible files in the first page: %d", len(files))
		verifyGoogleInputFixture(t, ctx, tools, scope)
		return
	}
	oauth.client.Transport = googleTransport(func(req *http.Request) (*http.Response, error) {
		response, err := http.DefaultTransport.RoundTrip(req)
		if err == nil {
			resource := strings.Join(strings.Split(req.URL.Path, "/")[:2], "/")
			t.Logf("Google %s %s%s returned %d", req.Method, req.URL.Host, resource, response.StatusCode)
		}
		return response, err
	})
	if os.Getenv("GOOGLE_DRIVE_TEST_DIAGNOSE_ONLY") == "true" {
		_, token, err := tools.access(ctx)
		if err != nil {
			t.Fatal(err)
		}
		query := "'" + scope.OutputFolder + "' in parents and trashed = false and name contains 'Flow PR03 synthetic verification '"
		params := url.Values{"q": {query}, "fields": {"files(id)"}, "pageSize": {"1"}, "orderBy": {"createdTime desc"}}
		var found struct{ Files []googleFile }
		if err := oauth.googleJSON(ctx, http.MethodGet, googleDrive+"/files?"+params.Encode(), token, nil, &found); err != nil {
			t.Fatal(err)
		}
		if len(found.Files) != 1 || !validGoogleID(found.Files[0].ID) {
			t.Fatal("no existing synthetic output document was available")
		}
		if _, err := oauth.revision(ctx, token, found.Files[0].ID); err != nil {
			var provider googleHTTPError
			if errors.As(err, &provider) {
				t.Fatalf("Google Docs revision: HTTP %d, reason %q", provider.status, provider.reason)
			}
			t.Fatalf("Google Docs revision: %v", err)
		}
		t.Log("The existing synthetic document revision is accessible.")
		return
	}
	title := "Flow PR03 synthetic verification " + uuid.NewString()
	const content = "Synthetic PR03 smoke test. This report contains no customer data."
	report, err := tools.CreateDocument(ctx, title, content)
	if err != nil {
		t.Fatalf("create and verify synthetic Google Doc: %v", err)
	}
	t.Logf("Verified synthetic report: %s", report.URL)

	if !scope.allDrive() {
		if _, err := tools.Read(ctx, report.ID); !errors.Is(err, ErrGoogleFile) {
			t.Fatalf("folder mode did not deny reading from the separate output folder: %v", err)
		}
		t.Log("Folder mode denied a read outside its configured input folder.")
		verifyGoogleInputFixture(t, ctx, tools, scope)
		return
	}
	verifyGoogleSearchAndRead(t, ctx, tools, title, report.ID)
}

func verifyGoogleInputFixture(t *testing.T, ctx context.Context, tools GoogleTools, scope googleCredential) {
	t.Helper()
	fixture := os.Getenv("GOOGLE_DRIVE_TEST_INPUT_FILE_ID")
	if fixture == "" {
		t.Skip("provide GOOGLE_DRIVE_TEST_INPUT_FILE_ID for a known synthetic document to verify search and read")
	}
	_, token, err := tools.access(ctx)
	if err != nil {
		t.Fatalf("refresh Google credentials: %v", err)
	}
	file, err := tools.source(ctx, scope, token, fixture)
	if err != nil {
		if errors.Is(err, ErrGoogleFile) && !scope.allDrive() {
			if metadata, metadataErr := tools.oauth.file(ctx, token, fixture); metadataErr == nil &&
				slices.Contains(metadata.Parents, scope.OutputFolder) {
				t.Log("The supplied fixture is still in the separate output folder.")
			}
			if validGoogleID(scope.InputFolder) {
				t.Logf("Connected input folder: https://drive.google.com/drive/folders/%s", scope.InputFolder)
			}
		}
		t.Fatalf("locate authorized test fixture: %v", err)
	}
	verifyGoogleSearchAndRead(t, ctx, tools, file.Name, file.ID)
}

func verifyGoogleSearchAndRead(t *testing.T, ctx context.Context, tools GoogleTools, title, id string) {
	t.Helper()
	files, err := tools.Search(ctx, title)
	if err != nil {
		t.Fatalf("search Google Drive for the synthetic fixture: %v", err)
	}
	if !slices.ContainsFunc(files, func(file GoogleFileResult) bool { return file.ID == id }) {
		t.Fatal("search did not return the synthetic fixture")
	}
	if text, err := tools.Read(ctx, id); err != nil || text == "" {
		t.Fatalf("read synthetic fixture: %v", err)
	}
	t.Log("Search found the synthetic fixture and read its content.")
}
