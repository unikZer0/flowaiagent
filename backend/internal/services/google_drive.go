package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"flow-ai-workforce/backend/internal/models"
)

const (
	googleDrive      = "https://www.googleapis.com/drive/v3"
	googleDocs       = "https://docs.googleapis.com/v1/documents"
	googleDocument   = "application/vnd.google-apps.document"
	googleFolder     = "application/vnd.google-apps.folder"
	googleMaxText    = 128 * 1024
	googleFileFields = "id,name,mimeType,parents,trashed,driveId,ownedByMe,isAppAuthorized,capabilities(canAddChildren,canEdit)"
)

var (
	googleIDPattern           = regexp.MustCompile(`^[A-Za-z0-9_-]{1,256}$`)
	ErrGoogleFile             = errors.New("file is unavailable, out of scope, or unsupported")
	ErrGoogleSize             = errors.New("Google response exceeded the allowed size")
	ErrGoogleVerify           = errors.New("the Google document write could not be verified")
	ErrGoogleEdit             = errors.New("provide a unique exact passage and an available document revision")
	ErrGoogleInputFolder      = errors.New("the Google account used for consent cannot open the configured input folder; check the Drive folder ID and account")
	ErrGoogleOutputFolder     = errors.New("the Google account did not grant Flow permission to create files in the output folder")
	ErrGoogleDriveDisabled    = errors.New("enable Google Drive API in the Google Cloud project that owns this OAuth client")
	ErrGoogleDocsDisabled     = errors.New("enable Google Docs API in the Google Cloud project that owns this OAuth client")
	ErrGoogleSearchIncomplete = errors.New("Drive could not search every location; try a narrower search or read a known file")
)

type googleHTTPError struct {
	status int
	reason string
}

func (googleHTTPError) Error() string { return ErrGoogleUnavailable.Error() }

func IsGoogleProviderError(err error) bool {
	var status googleHTTPError
	return errors.As(err, &status) || errors.Is(err, ErrGoogleUnavailable)
}

type googleToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

type googleFile struct {
	DriveID         string   `json:"driveId"`
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	MimeType        string   `json:"mimeType"`
	Parents         []string `json:"parents"`
	Trashed         bool     `json:"trashed"`
	OwnedByMe       bool     `json:"ownedByMe"`
	IsAppAuthorized bool     `json:"isAppAuthorized"`
	Capabilities    struct {
		CanAddChildren bool `json:"canAddChildren"`
		CanEdit        bool `json:"canEdit"`
	} `json:"capabilities"`
}

func validGoogleID(id string) bool { return googleIDPattern.MatchString(id) }

func (g *GoogleOAuth) request(ctx context.Context, method, target, accessToken, contentType string, body io.Reader, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, ErrGoogleUnavailable
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := g.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrGoogleUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		reason := ""
		isDocs := strings.HasPrefix(target, googleDocs+"/")
		isGmail := strings.HasPrefix(target, gmailUserEndpoint+"/")
		if isDocs || isGmail || strings.HasPrefix(target, googleDrive+"/") {
			reason = googleDriveErrorReason(resp.Body)
		}
		if reason == "SERVICE_DISABLED" || reason == "accessNotConfigured" {
			if isGmail {
				return nil, ErrGmailDisabled
			}
			if isDocs {
				return nil, ErrGoogleDocsDisabled
			}
			return nil, ErrGoogleDriveDisabled
		}
		return nil, googleHTTPError{status: resp.StatusCode, reason: reason}
	}
	result, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, ErrGoogleUnavailable
	}
	if int64(len(result)) > limit {
		return nil, ErrGoogleSize
	}
	return result, nil
}

func googleDriveErrorReason(body io.Reader) string {
	var payload struct {
		Error struct {
			Details []struct{ Reason string }
			Errors  []struct{ Reason string }
		}
	}
	if json.NewDecoder(io.LimitReader(body, 8192)).Decode(&payload) != nil {
		return ""
	}
	for _, entry := range payload.Error.Details {
		if reason := publicDriveReason(entry.Reason); reason != "" {
			return reason
		}
	}
	for _, entry := range payload.Error.Errors {
		if reason := publicDriveReason(entry.Reason); reason != "" {
			return reason
		}
	}
	return ""
}

func publicDriveReason(reason string) string {
	switch reason {
	case "SERVICE_DISABLED", "accessNotConfigured", "notFound", "insufficientFilePermissions",
		"teamDriveMembershipRequired", "domainPolicy", "appNotAuthorizedToFile", "ACCESS_TOKEN_SCOPE_INSUFFICIENT",
		"rateLimitExceeded", "userRateLimitExceeded", "dailyLimitExceeded", "forbidden":
		return reason
	default:
		return ""
	}
}

func (g *GoogleOAuth) token(ctx context.Context, form url.Values) (googleToken, error) {
	form.Set("client_id", g.config.ClientID)
	form.Set("client_secret", g.config.ClientSecret)
	body, err := g.request(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", "",
		"application/x-www-form-urlencoded", strings.NewReader(form.Encode()), 16384)
	if err != nil {
		return googleToken{}, err
	}
	defer clear(body)
	var token googleToken
	if json.Unmarshal(body, &token) != nil || token.AccessToken == "" {
		return googleToken{}, ErrGoogleUnavailable
	}
	return token, nil
}

func (g *GoogleOAuth) googleJSON(ctx context.Context, method, target, token string, input, output any) error {
	var reader io.Reader
	if input != nil {
		payload, err := json.Marshal(input)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}
	body, err := g.request(ctx, method, target, token, "application/json", reader, googleMaxText)
	if err != nil {
		return err
	}
	if output != nil && json.Unmarshal(body, output) != nil {
		return ErrGoogleUnavailable
	}
	return nil
}

func (g *GoogleOAuth) file(ctx context.Context, token, id string) (googleFile, error) {
	if !validGoogleID(id) {
		return googleFile{}, ErrGoogleFile
	}
	var result googleFile
	params := url.Values{"fields": {googleFileFields}, "supportsAllDrives": {"true"}}
	err := g.googleJSON(ctx, http.MethodGet, googleDrive+"/files/"+id+"?"+params.Encode(),
		token, nil, &result)
	var apiError googleHTTPError
	if errors.As(err, &apiError) && (apiError.status == http.StatusNotFound || apiError.status == http.StatusForbidden) {
		return googleFile{}, fmt.Errorf("%w: %w", ErrGoogleFile, err)
	}
	if err == nil && (result.ID != id || result.Trashed) {
		err = ErrGoogleFile
	}
	return result, err
}

type GoogleFolderAccess struct {
	GoogleAccount     string `json:"google_account,omitempty"`
	FileStatus        int    `json:"file_status,omitempty"`
	FileReason        string `json:"file_reason,omitempty"`
	SharedDriveStatus int    `json:"shared_drive_status,omitempty"`
	SharedDriveReason string `json:"shared_drive_reason,omitempty"`
}

func (GoogleFolderAccess) Error() string { return ErrGoogleInputFolder.Error() }
func (GoogleFolderAccess) Unwrap() error { return ErrGoogleInputFolder }

func (g *GoogleOAuth) inputFolder(ctx context.Context, token, id string) (googleFile, error) {
	if !validGoogleID(id) {
		return googleFile{}, ErrGoogleInputFolder
	}
	file, err := g.file(ctx, token, id)
	if err == nil {
		if file.MimeType != googleFolder {
			return googleFile{}, GoogleFolderAccess{FileStatus: http.StatusOK, FileReason: "not_a_folder"}
		}
		return file, nil
	}
	if !errors.Is(err, ErrGoogleFile) {
		return googleFile{}, err
	}
	var fileResponse googleHTTPError
	errors.As(err, &fileResponse)
	diagnostic := GoogleFolderAccess{FileStatus: fileResponse.status, FileReason: fileResponse.reason}
	var drive struct {
		ID           string `json:"id"`
		Capabilities struct {
			CanListChildren bool `json:"canListChildren"`
		} `json:"capabilities"`
	}
	params := url.Values{"fields": {"id,capabilities(canListChildren)"}}
	err = g.googleJSON(ctx, http.MethodGet, googleDrive+"/drives/"+id+"?"+params.Encode(), token, nil, &drive)
	var response googleHTTPError
	if errors.As(err, &response) && (response.status == http.StatusNotFound || response.status == http.StatusForbidden) {
		diagnostic.SharedDriveStatus = response.status
		diagnostic.SharedDriveReason = response.reason
		return googleFile{}, diagnostic
	}
	if err != nil {
		return googleFile{}, err
	}
	if drive.ID != id || !drive.Capabilities.CanListChildren {
		diagnostic.SharedDriveStatus = http.StatusOK
		diagnostic.SharedDriveReason = "cannot_list_children"
		return googleFile{}, diagnostic
	}
	return googleFile{ID: id, DriveID: id, MimeType: googleFolder}, nil
}

func (g *GoogleOAuth) account(ctx context.Context, token string) string {
	var about struct {
		User struct {
			Email string `json:"emailAddress"`
		}
	}
	params := url.Values{"fields": {"user(emailAddress)"}}
	if g.googleJSON(ctx, http.MethodGet, googleDrive+"/about?"+params.Encode(), token, nil, &about) != nil {
		return ""
	}
	return about.User.Email
}

func (g *GoogleOAuth) prepareFolders(ctx context.Context, token, inputFolderID string) (string, error) {
	if inputFolderID != "" {
		if _, err := g.inputFolder(ctx, token, inputFolderID); err != nil {
			return "", err
		}
	}
	outputID := g.config.OutputFolderID
	if outputID == "" {
		var created googleFile
		err := g.googleJSON(ctx, http.MethodPost, googleDrive+"/files?fields=id",
			token, map[string]string{"name": "Flow Demo Reports", "mimeType": googleFolder}, &created)
		if err != nil {
			return "", err
		}
		outputID = created.ID
	}
	output, err := g.file(ctx, token, outputID)
	if errors.Is(err, ErrGoogleFile) || (err == nil && !writableGoogleFolder(output)) {
		return "", ErrGoogleOutputFolder
	}
	if err != nil {
		return "", err
	}
	return outputID, nil
}

func writableGoogleFolder(file googleFile) bool {
	return file.MimeType == googleFolder && file.OwnedByMe && file.IsAppAuthorized && file.Capabilities.CanAddChildren
}

type GoogleTools struct {
	oauth               *GoogleOAuth
	company, connection string
	onDocumentProposal  func(GoogleEditProposal) error
}

// Tools binds a server-resolved connection to the tenant already authorized for the run.
func (g *GoogleOAuth) Tools(company, connection string) GoogleTools {
	return GoogleTools{oauth: g, company: company, connection: connection}
}

func (t GoogleTools) access(ctx context.Context) (googleCredential, string, error) {
	credential, err := t.oauth.getCredential(ctx, t.company, t.connection, true)
	if err != nil {
		return googleCredential{}, "", err
	}
	token, err := t.oauth.token(ctx, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {credential.RefreshToken},
	})
	if err != nil {
		return googleCredential{}, "", err
	}
	return credential, token.AccessToken, nil
}

type GoogleFileResult struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MimeType string `json:"mime_type"`
	URL      string `json:"url"`
}

func (t GoogleTools) Search(ctx context.Context, name string) ([]GoogleFileResult, error) {
	if utf8.RuneCountInString(name) > 200 || strings.ContainsAny(name, "\r\n\x00") {
		return nil, ErrGoogleInput
	}
	credential, token, err := t.access(ctx)
	if err != nil {
		return nil, err
	}
	query := "trashed = false and (mimeType = '" + googleDocument + "' or mimeType = 'text/plain')"
	var folder googleFile
	if !credential.allDrive() {
		folder, err = t.oauth.inputFolder(ctx, token, credential.InputFolder)
		if err != nil {
			return nil, err
		}
		query = "'" + credential.InputFolder + "' in parents and " + query
	}
	if name != "" {
		escaped := strings.NewReplacer("\\", "\\\\", "'", "\\'").Replace(name)
		query += " and name contains '" + escaped + "'"
	}
	params := url.Values{
		"q": {query}, "pageSize": {"25"}, "fields": {"incompleteSearch,files(id,name,mimeType,parents,trashed)"}, "orderBy": {"modifiedTime desc"},
		"supportsAllDrives": {"true"}, "includeItemsFromAllDrives": {"true"},
	}
	if credential.allDrive() {
		params.Set("corpora", "allDrives")
	} else if folder.DriveID != "" {
		params.Set("corpora", "drive")
		params.Set("driveId", folder.DriveID)
	}
	var list struct {
		Files            []googleFile
		IncompleteSearch bool
	}
	if err := t.oauth.googleJSON(ctx, http.MethodGet, googleDrive+"/files?"+params.Encode(), token, nil, &list); err != nil {
		return nil, err
	}
	if list.IncompleteSearch {
		return nil, ErrGoogleSearchIncomplete
	}
	result := make([]GoogleFileResult, 0, len(list.Files))
	for _, f := range list.Files {
		if validGoogleID(f.ID) && !f.Trashed && (credential.allDrive() || slices.Contains(f.Parents, credential.InputFolder)) &&
			(f.MimeType == googleDocument || f.MimeType == "text/plain") {
			link := "https://drive.google.com/open?" + url.Values{"id": {f.ID}}.Encode()
			if f.MimeType == googleDocument {
				link = "https://docs.google.com/document/d/" + f.ID + "/edit"
			}
			result = append(result, GoogleFileResult{ID: f.ID, Name: f.Name, MimeType: f.MimeType, URL: link})
		}
	}
	return result, nil
}

func (t GoogleTools) source(ctx context.Context, credential googleCredential, token, id string) (googleFile, error) {
	file, err := t.oauth.file(ctx, token, id)
	if err != nil {
		return googleFile{}, err
	}
	if (!credential.allDrive() && !slices.Contains(file.Parents, credential.InputFolder)) ||
		(file.MimeType != googleDocument && file.MimeType != "text/plain") {
		return googleFile{}, ErrGoogleFile
	}
	return file, nil
}

func (g *GoogleOAuth) text(ctx context.Context, token string, file googleFile) (string, error) {
	target := googleDrive + "/files/" + file.ID + "?alt=media&supportsAllDrives=true"
	if file.MimeType == googleDocument {
		target = googleDrive + "/files/" + file.ID + "/export?mimeType=text%2Fplain"
	}
	body, err := g.request(ctx, http.MethodGet, target, token, "", nil, googleMaxText)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(body) {
		return "", ErrGoogleFile
	}
	return strings.TrimPrefix(string(body), "\uFEFF"), nil
}

func (t GoogleTools) Read(ctx context.Context, id string) (string, error) {
	credential, token, err := t.access(ctx)
	if err != nil {
		return "", err
	}
	file, err := t.source(ctx, credential, token, id)
	if err != nil {
		return "", err
	}
	return t.oauth.text(ctx, token, file)
}

type GoogleReport struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

func (t GoogleTools) CreateDocument(ctx context.Context, title, text string) (GoogleReport, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 200 || strings.ContainsRune(title, 0) ||
		strings.TrimSpace(text) == "" || len(text) > googleMaxText/2 || strings.ContainsRune(text, 0) {
		return GoogleReport{}, ErrGoogleInput
	}
	credential, token, err := t.access(ctx)
	if err != nil {
		return GoogleReport{}, err
	}
	output, err := t.oauth.file(ctx, token, credential.OutputFolder)
	if err != nil || !writableGoogleFolder(output) {
		return GoogleReport{}, ErrGoogleFolder
	}
	var created googleFile
	if err := t.oauth.googleJSON(ctx, http.MethodPost, googleDrive+"/files?fields=id",
		token, map[string]any{"name": title, "mimeType": googleDocument, "parents": []string{credential.OutputFolder}}, &created); err != nil {
		return GoogleReport{}, err
	}
	file, err := t.oauth.file(ctx, token, created.ID)
	if err != nil || file.MimeType != googleDocument || !file.OwnedByMe || !slices.Contains(file.Parents, credential.OutputFolder) {
		return GoogleReport{}, ErrGoogleVerify
	}
	revision, err := t.oauth.revision(ctx, token, file.ID)
	if err != nil {
		return GoogleReport{}, fmt.Errorf("%w: read the new document revision: %w", ErrGoogleVerify, err)
	}
	text = normalizeGoogleText(text)
	update := map[string]any{
		"writeControl": map[string]string{"requiredRevisionId": revision},
		"requests":     []any{map[string]any{"insertText": map[string]any{"location": map[string]int{"index": 1}, "text": text}}},
	}
	if err := t.oauth.googleJSON(ctx, http.MethodPost, googleDocs+"/"+file.ID+":batchUpdate", token, update, nil); err != nil {
		return GoogleReport{}, fmt.Errorf("%w: insert report content: %w", ErrGoogleVerify, err)
	}
	actual, err := t.oauth.reportBody(ctx, token, file.ID)
	if err != nil {
		return GoogleReport{}, fmt.Errorf("%w: read back report body: %w", ErrGoogleVerify, err)
	}
	if actual != text+"\n" {
		return GoogleReport{}, ErrGoogleVerify
	}
	final, err := t.oauth.file(ctx, token, file.ID)
	if err != nil || !final.OwnedByMe || !slices.Contains(final.Parents, credential.OutputFolder) {
		return GoogleReport{}, ErrGoogleVerify
	}
	return GoogleReport{file.ID, "https://docs.google.com/document/d/" + file.ID + "/edit"}, nil
}

func (g *GoogleOAuth) reportBody(ctx context.Context, token, id string) (string, error) {
	var doc struct {
		DocumentID string
		Body       struct {
			Content []struct {
				SectionBreak *struct{}
				Paragraph    *struct {
					Elements []struct {
						TextRun *struct{ Content string }
					}
				}
			}
		}
	}
	fields := url.Values{"fields": {"documentId,body(content(sectionBreak,paragraph(elements(textRun(content)))))"}}
	// Each newline can expand into a paragraph with its own JSON structure.
	response, err := g.request(ctx, http.MethodGet, googleDocs+"/"+id+"?"+fields.Encode(), token, "", nil, 64*googleMaxText)
	if err != nil {
		return "", err
	}
	defer clear(response)
	if err := json.Unmarshal(response, &doc); err != nil || doc.DocumentID != id {
		return "", ErrGoogleVerify
	}
	var text strings.Builder
	for i, block := range doc.Body.Content {
		if block.Paragraph == nil {
			// A newly created Google Doc starts with a section break.
			if i == 0 && block.SectionBreak != nil {
				continue
			}
			return "", ErrGoogleVerify
		}
		for _, element := range block.Paragraph.Elements {
			if element.TextRun == nil {
				return "", ErrGoogleVerify
			}
			text.WriteString(element.TextRun.Content)
		}
	}
	return text.String(), nil
}

type GoogleEditProposal = models.DocumentEdit

func (t GoogleTools) PrepareUpdate(ctx context.Context, id, exact, replacement string) (GoogleEditProposal, error) {
	if exact == "" || exact == replacement || len(exact) > 16384 || len(replacement) > 16384 ||
		strings.ContainsRune(exact, 0) || strings.ContainsRune(replacement, 0) {
		return GoogleEditProposal{}, ErrGoogleEdit
	}
	credential, token, err := t.access(ctx)
	if err != nil {
		return GoogleEditProposal{}, err
	}
	file, err := t.source(ctx, credential, token, id)
	if err != nil || file.MimeType != googleDocument {
		return GoogleEditProposal{}, ErrGoogleFile
	}
	before, err := t.oauth.revision(ctx, token, id)
	if err != nil {
		return GoogleEditProposal{}, err
	}
	text, err := t.oauth.text(ctx, token, file)
	if err != nil {
		return GoogleEditProposal{}, err
	}
	after, err := t.oauth.revision(ctx, token, id)
	if err != nil || before != after || strings.Count(normalizeGoogleText(text), exact) != 1 {
		return GoogleEditProposal{}, ErrGoogleEdit
	}
	return GoogleEditProposal{id, before, exact, replacement}, nil
}

func (g *GoogleOAuth) revision(ctx context.Context, token, id string) (string, error) {
	var result struct {
		DocumentID string `json:"documentId"`
		RevisionID string `json:"revisionId"`
	}
	err := g.googleJSON(ctx, http.MethodGet, googleDocs+"/"+id+"?fields=documentId,revisionId", token, nil, &result)
	if err == nil && (result.DocumentID != id || result.RevisionID == "") {
		err = ErrGoogleEdit
	}
	return result.RevisionID, err
}

func normalizeGoogleText(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
}
