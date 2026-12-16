package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"
)

type documentUpdateProposal struct {
	Edit         models.DocumentEdit
	DriveID      string
	AgentVersion int64
}

func (s *DemoChat) loadApprovalPreview(ctx context.Context, approval *models.GmailApproval) error {
	if approval.ActionType == models.ChangeOdooTask {
		edit, err := s.odooPreview(ctx, *approval)
		if err == nil {
			edit.ConnectionFingerprint, edit.Revision = "", ""
			approval.OdooTaskChange = &edit
		}
		return err
	}
	if approval.ActionType == models.CreateCalendarEvent {
		event, err := s.calendarPreview(ctx, *approval)
		if err == nil {
			approval.CalendarEvent = &event
		}
		return err
	}
	if approval.ActionType == models.PrepareGoogleUpdate {
		edit, err := s.documentPreview(ctx, *approval)
		if err == nil {
			approval.DocumentEdit = &edit
		}
		return err
	}
	draft, err := s.gmailPreview(ctx, *approval)
	if err == nil {
		approval.Preview = &draft
	}
	return err
}

func (s *DemoChat) documentPreview(ctx context.Context, approval models.GmailApproval) (models.DocumentEdit, error) {
	var edit models.DocumentEdit
	raw, err := s.approvalPayload(ctx, approval)
	if err != nil {
		return edit, err
	}
	defer clear(raw)
	if json.Unmarshal(raw, &edit) != nil || !validGoogleID(edit.DocumentID) || edit.RevisionID == "" || !validDocumentReplacement(edit.ExactText, edit.Replacement) {
		return models.DocumentEdit{}, repositories.ErrApprovalUnavailable
	}
	return edit, nil
}

func validDocumentReplacement(exact, replacement string) bool {
	return strings.TrimSpace(exact) != "" && exact != replacement && len(exact)+len(replacement) <= 2400 &&
		!strings.ContainsFunc(exact, unicode.IsControl) && !strings.ContainsFunc(replacement, unicode.IsControl) &&
		!strings.ContainsRune(replacement, '\u2028') && !strings.ContainsRune(replacement, '\u2029')
}

func documentReplacement(body string, edit models.DocumentEdit) (start, end int, expected string, err error) {
	if !validDocumentReplacement(edit.ExactText, edit.Replacement) || strings.Index(body, edit.ExactText) == -1 || strings.Index(body, edit.ExactText) != strings.LastIndex(body, edit.ExactText) {
		return 0, 0, "", ErrGoogleEdit
	}
	before, after, _ := strings.Cut(body, edit.ExactText)
	start = 1 + len(utf16.Encode([]rune(before)))
	end = start + len(utf16.Encode([]rune(edit.ExactText)))
	return start, end, before + edit.Replacement + after, nil
}

var ErrDocumentWriteAccess = errors.New("Google Drive must grant Flow edit access to this document")

func (t GoogleTools) checkDocumentProposal(ctx context.Context, edit models.DocumentEdit) error {
	credential, token, err := t.access(ctx)
	if err != nil {
		return err
	}
	file, err := t.source(ctx, credential, token, edit.DocumentID)
	if err != nil {
		return err
	}
	if !file.IsAppAuthorized || !file.Capabilities.CanEdit {
		return ErrDocumentWriteAccess
	}
	body, err := t.oauth.reportBody(ctx, token, edit.DocumentID)
	if err != nil {
		return err
	}
	_, _, _, err = documentReplacement(body, edit)
	return err
}

var documentClock = regexp.MustCompile(`(?i)\b(?:0?[1-9]|1[0-2])(?::[0-5][0-9])?\s*(?:am|pm)\b|\b(?:[01]?[0-9]|2[0-3]):[0-5][0-9]\b`)
var documentMeeting = regexp.MustCompile(`(?i)\b(?:review|meeting|appointment|call|interview|briefing|demo|workshop)\b|\x{0E1B}\x{0E23}\x{0E30}\x{0E0A}\x{0E38}\x{0E21}`)

func calendarSuggestionForEdit(body string, edit models.DocumentEdit) string {
	beforeTime := documentClock.FindString(edit.ExactText)
	afterTime := documentClock.FindString(edit.Replacement)
	if beforeTime == "" || afterTime == "" || strings.EqualFold(beforeTime, afterTime) {
		return ""
	}
	before, after, found := strings.Cut(body, edit.ExactText)
	if !found {
		return ""
	}
	editedLine := before[strings.LastIndexByte(before, '\n')+1:] + edit.Replacement
	if ending, _, _ := strings.Cut(after, "\n"); ending != "" {
		editedLine += ending
	}
	if !documentMeeting.MatchString(editedLine) {
		return ""
	}
	return "Would you like to add this to Google Calendar at " + afterTime + "? Tell me the date and how long it should last."
}

func (s *DemoChat) applyApprovedDocument(ctx context.Context, item repositories.ClaimedExecution, approval models.GmailApproval) (string, string, bool, error) {
	if _, err := s.auth.activeMember(ctx, item.MemberID, true); err != nil {
		return "", "", false, err
	}
	if err := s.engine.checkLineAccess(ctx, item); err != nil {
		return "", "", false, err
	}
	edit, err := s.documentPreview(ctx, approval)
	if err != nil {
		return "", "", false, err
	}
	g := s.engine.google
	tools := g.Tools(item.CompanyID, approval.DriveID)
	credential, token, err := tools.access(ctx)
	if err != nil {
		return "", "", false, err
	}
	file, err := tools.source(ctx, credential, token, edit.DocumentID)
	if err != nil || file.MimeType != googleDocument {
		return "", "", false, ErrGoogleFile
	}
	if !file.IsAppAuthorized || !file.Capabilities.CanEdit {
		return "", "", false, ErrDocumentWriteAccess
	}
	revision, err := g.revision(ctx, token, edit.DocumentID)
	if err != nil {
		return "", "", false, err
	}
	if revision != edit.RevisionID {
		return "", "", false, ErrGoogleEdit
	}
	body, err := g.reportBody(ctx, token, edit.DocumentID)
	if err != nil {
		return "", "", false, err
	}
	start, end, expected, err := documentReplacement(body, edit)
	if err != nil {
		return "", "", false, err
	}
	requests := []any{map[string]any{"deleteContentRange": map[string]any{"range": map[string]int{"startIndex": start, "endIndex": end}}}}
	if edit.Replacement != "" {
		requests = append(requests, map[string]any{"insertText": map[string]any{"location": map[string]int{"index": start}, "text": edit.Replacement}})
	}
	if err := s.store.ConsumeGmailApproval(ctx, approval); err != nil {
		return "", "", false, err
	}
	update := map[string]any{"writeControl": map[string]string{"requiredRevisionId": edit.RevisionID}, "requests": requests}
	if err := g.googleJSON(ctx, http.MethodPost, googleDocs+"/"+edit.DocumentID+":batchUpdate", token, update, nil); err != nil {
		var status googleHTTPError
		if errors.As(err, &status) && (status.status == 400 || status.status == 403 || status.status == 404) {
			return "", "", false, err
		}
		return "", "", true, err
	}
	verified, err := g.reportBody(ctx, token, edit.DocumentID)
	if err != nil || verified != expected {
		return "", "", true, ErrGoogleVerify
	}
	var suggestion string
	if credential.SharedGrant && credential.CalendarGrant {
		if advice := calendarSuggestionForEdit(body, edit); advice != "" {
			worker, err := s.engine.agents.Get(ctx, item.CompanyID, item.AgentID)
			if err == nil && slices.Contains(worker.ToolIDs, models.CreateCalendarEvent) {
				suggestion = advice
			}
		}
	}
	return "https://docs.google.com/document/d/" + edit.DocumentID + "/edit", suggestion, true, nil
}
