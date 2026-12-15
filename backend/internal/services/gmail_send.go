package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"unicode"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"
)

var ErrGmailDraft = errors.New("provide valid email recipients, a subject, and a plain text message")
var ErrGmailApprovalStorage = errors.New("connect private Google Drive storage to review and approve Gmail sends")

type gmailSendProposal struct {
	Draft            models.GmailDraft
	DriveID, GmailID string
	AgentVersion     int64
}

func normalizeGmailDraft(input models.GmailDraft) (models.GmailDraft, error) {
	if len(input.To) == 0 || len(input.To) > 20 || len(input.Subject) > 240 || len(input.Body) > 12000 ||
		strings.TrimSpace(input.Body) == "" || strings.ContainsRune(input.Body, 0) || strings.ContainsFunc(input.Subject, unicode.IsControl) {
		return models.GmailDraft{}, ErrGmailDraft
	}
	recipients := make([]string, 0, len(input.To))
	for _, value := range input.To {
		if strings.ContainsFunc(value, unicode.IsControl) {
			return models.GmailDraft{}, ErrGmailDraft
		}
		address, err := mail.ParseAddress(strings.TrimSpace(value))
		if err != nil || len(address.Address) > 254 {
			return models.GmailDraft{}, ErrGmailDraft
		}
		recipients = append(recipients, address.Address)
	}
	input.To = recipients
	return input, nil
}

func (g *GoogleOAuth) privateApprovalDoc(ctx context.Context, token, id string) error {
	item, err := g.file(ctx, token, id)
	if err != nil || !item.OwnedByMe || item.MimeType != googleDocument || item.DriveID != "" {
		return ErrGmailApprovalStorage
	}
	var acl struct {
		Permissions   []struct{ Role, Type string }
		NextPageToken string
	}
	err = g.googleJSON(ctx, http.MethodGet, googleDrive+"/files/"+id+"/permissions?fields=nextPageToken,permissions(role,type)", token, nil, &acl)
	if err != nil || acl.NextPageToken != "" || len(acl.Permissions) != 1 || acl.Permissions[0].Role != "owner" || acl.Permissions[0].Type != "user" {
		return ErrGmailApprovalStorage
	}
	return nil
}

func (s *DemoChat) storeGmailProposal(ctx context.Context, item repositories.ClaimedExecution, proposal gmailSendProposal) error {
	return s.storeApprovalProposal(ctx, item, models.GmailApproval{ActionType: models.SendGmailMessage, DriveID: proposal.DriveID, GmailID: proposal.GmailID, AgentVersion: proposal.AgentVersion}, proposal.Draft)
}

func (s *DemoChat) storeApprovalProposal(ctx context.Context, item repositories.ClaimedExecution, approval models.GmailApproval, payload any) error {
	g := s.engine.google
	_, token, err := g.Tools(item.CompanyID, approval.DriveID).access(ctx)
	if err != nil {
		return ErrGmailApprovalStorage
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	var created googleFile
	if err := g.googleJSON(ctx, http.MethodPost, googleDrive+"/files?fields=id", token,
		map[string]string{"name": "Flow private approval", "mimeType": googleDocument}, &created); err != nil {
		return ErrGmailApprovalStorage
	}
	if err := g.privateApprovalDoc(ctx, token, created.ID); err != nil {
		return err
	}
	revision, err := g.revision(ctx, token, created.ID)
	if err != nil {
		return ErrGmailApprovalStorage
	}
	update := map[string]any{"writeControl": map[string]string{"requiredRevisionId": revision},
		"requests": []any{map[string]any{"insertText": map[string]any{"location": map[string]int{"index": 1}, "text": encoded}}}}
	if err := g.googleJSON(ctx, http.MethodPost, googleDocs+"/"+created.ID+":batchUpdate", token, update, nil); err != nil {
		return ErrGmailApprovalStorage
	}
	body, err := g.reportBody(ctx, token, created.ID)
	if err != nil || body != encoded+"\n" {
		return ErrGmailApprovalStorage
	}
	if err := g.privateApprovalDoc(ctx, token, created.ID); err != nil {
		return err
	}
	approval.ID = item.ID
	approval.ProposalRef = created.ID
	approval.Digest = approvalDigest(approval, raw)
	return s.store.PrepareGmailApproval(ctx, approval)
}

func approvalDigest(approval models.GmailApproval, raw []byte) string {
	hash := sha256.New()
	hash.Write([]byte(approval.ActionType + "\x00" + approval.ID + "\x00" + approval.GmailID + "\x00" + approval.DriveID + "\x00"))
	hash.Write(raw)
	return hex.EncodeToString(hash.Sum(nil))
}

func (s *DemoChat) approvalPayload(ctx context.Context, approval models.GmailApproval) ([]byte, error) {
	g := s.engine.google
	if g == nil {
		return nil, ErrGmailApprovalStorage
	}
	_, token, err := g.Tools(approval.CompanyID, approval.DriveID).access(ctx)
	if err != nil {
		return nil, ErrGmailApprovalStorage
	}
	if err := g.privateApprovalDoc(ctx, token, approval.ProposalRef); err != nil {
		return nil, err
	}
	body, err := g.reportBody(ctx, token, approval.ProposalRef)
	if err != nil {
		return nil, err
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(body, "\n"))
	if err != nil || approvalDigest(approval, raw) != approval.Digest {
		return nil, repositories.ErrApprovalUnavailable
	}
	return raw, nil
}

func (s *DemoChat) gmailPreview(ctx context.Context, approval models.GmailApproval) (models.GmailDraft, error) {
	raw, err := s.approvalPayload(ctx, approval)
	if err != nil {
		return models.GmailDraft{}, err
	}
	var draft models.GmailDraft
	if err := json.Unmarshal(raw, &draft); err != nil {
		return models.GmailDraft{}, err
	}
	return normalizeGmailDraft(draft)
}

func (s *DemoChat) GmailApproval(ctx context.Context, bearer, id string) (models.GmailApproval, error) {
	member, err := s.auth.sessionMember(ctx, bearer, true)
	if err != nil {
		return models.GmailApproval{}, err
	}
	approval, err := s.store.GmailApproval(ctx, member.Company.ID, member.ID, id)
	if err != nil || approval.Status != "pending" {
		return approval, err
	}
	if err := s.loadApprovalPreview(ctx, &approval); err != nil {
		return models.GmailApproval{}, err
	}
	return approval, nil
}

func (s *DemoChat) DecideGmailApproval(ctx context.Context, bearer, id, decision, digest string, version int64) (models.GmailApproval, error) {
	member, err := s.auth.sessionMember(ctx, bearer, true)
	if err != nil {
		return models.GmailApproval{}, err
	}
	if (decision != "approve" && decision != "reject") || version != 1 {
		return models.GmailApproval{}, ErrGmailDraft
	}
	approval, err := s.store.GmailApproval(ctx, member.Company.ID, member.ID, id)
	if err != nil {
		return models.GmailApproval{}, err
	}
	return s.decideGmailApproval(ctx, approval, decision, digest)
}

func (s *DemoChat) decideGmailApproval(ctx context.Context, approval models.GmailApproval, decision, digest string) (models.GmailApproval, error) {
	if approval.Digest != digest || approval.Status != "pending" {
		return models.GmailApproval{}, repositories.ErrApprovalUnavailable
	}
	if decision == "approve" {
		if err := s.loadApprovalPreview(ctx, &approval); err != nil {
			return models.GmailApproval{}, err
		}
	}
	if err := s.store.DecideGmailApproval(ctx, approval, decision); err != nil {
		return models.GmailApproval{}, err
	}
	return s.store.GmailApproval(ctx, approval.CompanyID, approval.MemberID, approval.ID)
}

func (s *DemoChat) sendApprovedGmail(ctx context.Context, item repositories.ClaimedExecution, approval models.GmailApproval) (string, bool, error) {
	if _, err := s.auth.activeMember(ctx, item.MemberID, true); err != nil {
		return "", false, err
	}
	if err := s.engine.checkLineAccess(ctx, item); err != nil {
		return "", false, err
	}
	draft, err := s.gmailPreview(ctx, approval)
	if err != nil {
		return "", false, err
	}
	g := s.engine.google
	mailbox, token, err := g.gmailAccess(ctx, item.CompanyID, approval.GmailID)
	if err != nil {
		return "", false, err
	}
	current, err := s.engine.agents.Get(ctx, item.CompanyID, item.AgentID)
	if err != nil || !current.Active || current.Version != approval.AgentVersion || !slices.Contains(current.ConnectionIDs, approval.DriveID) ||
		!slices.Contains(current.ConnectionIDs, approval.GmailID) || !slices.Contains(current.ToolIDs, models.SendGmailMessage) {
		return "", false, repositories.ErrExecutionAgentInactive
	}
	raw, err := gmailWireMessage(mailbox.Mailbox, draft)
	if err != nil {
		return "", false, err
	}
	if err := s.store.ConsumeGmailApproval(ctx, approval); err != nil {
		return "", false, err
	}
	var sent gmailMessageRef
	if err := g.googleJSON(ctx, http.MethodPost, gmailUserEndpoint+"/messages/send", token, map[string]string{"raw": raw}, &sent); err != nil {
		return "", true, err
	}
	if !validGoogleID(sent.ID) || !validGoogleID(sent.ThreadID) {
		return "", true, ErrGmailUnavailable
	}
	var verified struct {
		ID, ThreadID string
		LabelIDs     []string
	}
	if err := g.googleJSON(ctx, http.MethodGet, gmailUserEndpoint+"/messages/"+sent.ID+"?format=minimal&fields=id,threadId,labelIds", token, nil, &verified); err != nil {
		return "", true, err
	}
	if verified.ID != sent.ID || verified.ThreadID != sent.ThreadID || !slices.Contains(verified.LabelIDs, "SENT") {
		return "", true, ErrGmailUnavailable
	}
	return sent.link(mailbox.Mailbox).URL, true, nil
}

func gmailWireMessage(mailbox string, draft models.GmailDraft) (string, error) {
	sender, err := mail.ParseAddress(mailbox)
	if err != nil || strings.ContainsFunc(mailbox, unicode.IsControl) {
		return "", ErrGmailDraft
	}
	draft, err = normalizeGmailDraft(draft)
	if err != nil {
		return "", err
	}
	recipients := make([]string, 0, len(draft.To))
	for _, address := range draft.To {
		recipients = append(recipients, (&mail.Address{Address: address}).String())
	}
	var message bytes.Buffer
	message.WriteString("From: " + sender.String() + "\r\nTo: " + strings.Join(recipients, ",\r\n ") + "\r\nSubject: " +
		mime.BEncoding.Encode("UTF-8", draft.Subject) + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	writer := quotedprintable.NewWriter(&message)
	if _, err := writer.Write([]byte(draft.Body)); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(message.Bytes()), nil
}

func (s *DemoChat) ListApprovals(ctx context.Context, bearer string, limit, offset int) ([]models.GmailApproval, int, error) {
	member, err := s.auth.sessionMember(ctx, bearer, false)
	if err != nil {
		return nil, 0, err
	}
	return s.store.ListApprovals(ctx, member.Company.ID, member.ID, limit, offset)
}
