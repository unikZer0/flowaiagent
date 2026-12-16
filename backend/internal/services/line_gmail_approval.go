package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func lineGmailDecision(key []byte, item repositories.ClaimedExecution, digest, action string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(strings.Join([]string{"line-gmail-v1", item.ID, item.CompanyID, item.MemberID, item.AgentID, item.LineConnection, item.LineUser, digest, action}, "\x00")))
	return "gmail:" + item.ID + ":" + action + ":" + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s Line) acceptGmailPostback(ctx context.Context, company, connection, token string, event lineEvent) error {
	data := strings.Split(event.Postback.Data, ":")
	if len(data) != 4 || data[0] != "gmail" || (data[2] != "approve" && data[2] != "reject") {
		return nil
	}
	id, err := uuid.Parse(data[1])
	if err != nil || id.String() != data[1] {
		return nil
	}
	memberID, worker, err := s.Store.Binding(ctx, connection, event.Source.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	member, err := s.Auth.activeMember(ctx, memberID, true)
	if errors.Is(err, ErrDemoForbidden) || errors.Is(err, ErrDemoUnauthorized) {
		return nil
	}
	if err != nil {
		return err
	}
	if member.Company.ID != company {
		return nil
	}
	item := repositories.ClaimedExecution{ID: id.String(), CompanyID: company, MemberID: memberID, AgentID: worker, LineConnection: connection, LineUser: event.Source.UserID}
	approval, err := s.Chat.store.GmailApproval(ctx, company, memberID, item.ID)
	if errors.Is(err, repositories.ErrApprovalUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	if approval.AgentID != worker || !hmac.Equal([]byte(event.Postback.Data), []byte(lineGmailDecision(s.Chat.digestKey, item, approval.Digest, data[2]))) {
		return nil
	}
	document := approval.ActionType == models.PrepareGoogleUpdate
	odoo := approval.ActionType == models.ChangeOdooTask
	calendar := approval.ActionType == models.CreateCalendarEvent
	text := "This approval has already been handled or expired."
	if approval.Status == "pending" {
		_, err = s.Chat.decideGmailApproval(ctx, approval, data[2], approval.Digest)
		switch {
		case errors.Is(err, repositories.ErrApprovalUnavailable):
		case errors.Is(err, ErrGmailApprovalStorage):
			text = "The private proposal is unavailable. No change was applied."
		case err != nil:
			return err
		case odoo && data[2] == "approve":
			text = "Confirmed. I will apply the Odoo task change and send the verified result here."
		case odoo:
			text = "Rejected. No Odoo task was changed."
		case calendar && data[2] == "approve":
			text = "Confirmed. I will create the Calendar event and send the verified link here."
		case calendar:
			text = "Rejected. No Calendar event was created."
		case document && data[2] == "approve":
			text = "Confirmed. I will edit the Google Doc and send the verified result here."
		case document:
			text = "Rejected. The Google Doc was not edited."
		case data[2] == "approve":
			text = "Confirmed. I will send the email and post the verified result here."
		default:
			text = "Rejected. No email was sent."
		}
	}
	return lineReply(ctx, token, event.ReplyToken, map[string]string{"type": "text", "text": text})
}

func (s Line) gmailApprovalCard(ctx context.Context, item repositories.ClaimedExecution) ([]any, error) {
	approval, err := s.Chat.store.GmailApproval(ctx, item.CompanyID, item.MemberID, item.ID)
	if err != nil {
		return nil, err
	}
	if approval.Status != "pending" {
		return []any{map[string]string{"type": "text", "text": "This approval is no longer pending."}}, nil
	}
	if approval.ActionType == models.ChangeOdooTask {
		change, err := s.Chat.odooPreview(ctx, approval)
		if err != nil {
			return nil, err
		}
		lines := []string{fmt.Sprintf("Create a task in project #%d", change.ProjectID)}
		if change.Action == "update" {
			lines = []string{fmt.Sprintf("Update task #%d: %s", change.RecordID, change.PreviousName)}
		}
		if change.Name != "" {
			lines = append(lines, "New name: "+change.Name)
		}
		if change.StageID > 0 {
			lines = append(lines, fmt.Sprintf("Stage: #%d", change.StageID))
		}
		return lineApprovalCard(s.Chat.digestKey, item, approval.Digest, "Review Odoo task", "Approve Odoo change", lines, nil), nil
	}
	if approval.ActionType == models.CreateCalendarEvent {
		event, err := s.Chat.calendarPreview(ctx, approval)
		if err != nil {
			return nil, err
		}
		guests := "No guests"
		if len(event.Guests) > 0 {
			guests = "Invitations: " + strings.Join(event.Guests, ", ")
		}
		return lineApprovalCard(s.Chat.digestKey, item, approval.Digest, "Review Calendar event", "Approve and create",
			[]string{event.Title, "Start: " + event.Start, "End: " + event.End, "Timezone: " + event.Timezone, guests}, nil), nil
	}
	if approval.ActionType == models.PrepareGoogleUpdate {
		edit, err := s.Chat.documentPreview(ctx, approval)
		if err != nil {
			return nil, err
		}
		replacement := edit.Replacement
		if replacement == "" {
			replacement = "(Delete the passage)"
		}
		return lineApprovalCard(s.Chat.digestKey, item, approval.Digest, "Review document edit", "Approve and edit",
			[]string{"https://docs.google.com/document/d/" + edit.DocumentID + "/edit", "Before: " + edit.ExactText, "After: " + replacement}, nil), nil
	}
	draft, err := s.Chat.gmailPreview(ctx, approval)
	if err != nil {
		return nil, err
	}
	return lineGmailCard(s.Chat.digestKey, item, approval.Digest, draft), nil
}

func lineGmailCard(key []byte, item repositories.ClaimedExecution, digest string, draft models.GmailDraft) []any {
	subject := draft.Subject
	if subject == "" {
		subject = "(No subject)"
	}
	body := []string{"To: " + strings.Join(draft.To, ", "), "Subject: " + subject}
	messages := []any{}
	if len(draft.Body) <= 2500 {
		body = append(body, draft.Body)
	} else {
		body = append(body, "Review the complete email body in the messages above.")
		for remaining := draft.Body; remaining != ""; {
			part := limitLineText(remaining, 4000)
			messages = append(messages, map[string]string{"type": "text", "text": part})
			remaining = remaining[len(part):]
		}
	}
	return lineApprovalCard(key, item, digest, "Review email", "Approve and send", body, messages)
}

func lineApprovalCard(key []byte, item repositories.ClaimedExecution, digest, title, approve string, lines []string, messages []any) []any {
	confirm := linePostbackButton(approve, lineGmailDecision(key, item, digest, "approve"), "#765500")
	reject := linePostbackButton("Reject", lineGmailDecision(key, item, digest, "reject"), "#51483C")
	return lineReviewCard(title, lines, messages, confirm, reject)
}

func linePostbackButton(label, data, color string) map[string]any {
	return map[string]any{"type": "button", "style": "primary", "height": "sm", "color": color,
		"action": map[string]string{"type": "postback", "label": label, "data": data, "displayText": label}}
}

func lineReviewCard(title string, lines []string, messages []any, buttons ...map[string]any) []any {
	text := func(value string) map[string]any {
		return map[string]any{"type": "text", "text": value, "wrap": true, "size": "sm", "color": "#262019"}
	}
	body := make([]any, 0, len(lines))
	for _, entry := range lines {
		body = append(body, text(entry))
	}
	heading := text(title)
	heading["weight"] = "bold"
	heading["size"] = "xl"
	return append(messages, map[string]any{"type": "flex", "altText": title,
		"contents": map[string]any{"type": "bubble",
			"header": map[string]any{"type": "box", "layout": "vertical", "backgroundColor": "#FFD54F", "contents": []any{heading}},
			"body":   map[string]any{"type": "box", "layout": "vertical", "spacing": "md", "contents": body},
			"footer": map[string]any{"type": "box", "layout": "vertical", "spacing": "sm", "contents": buttons},
		}})
}
