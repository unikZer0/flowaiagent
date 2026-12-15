package services

import (
	"encoding/json"
	"strings"
	"testing"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"
)

func TestLineGmailCardPreservesPreviewAndBindsDecision(t *testing.T) {
	item := repositories.ClaimedExecution{ID: "execution", CompanyID: "company", AgentID: "worker", MemberID: "member", LineConnection: "connection", LineUser: "user"}
	key := []byte("test signing key")
	draft := models.GmailDraft{To: []string{"example@example.invalid"}, Subject: "Subject", Body: strings.Repeat("a", 12000)}
	messages := lineGmailCard(key, item, "digest", draft)
	var body strings.Builder
	for _, message := range messages[:len(messages)-1] {
		body.WriteString(message.(map[string]string)["text"])
	}
	bubble, err := json.Marshal(messages[len(messages)-1])
	if err != nil || len(messages) > 5 || body.String() != draft.Body || !strings.Contains(string(bubble), "#FFD54F") ||
		!strings.Contains(string(bubble), lineGmailDecision(key, item, "digest", "approve")) {
		t.Fatal("card did not render the exact preview and approval button")
	}
	before := lineGmailDecision(key, item, "digest", "approve")
	if before == lineGmailDecision(key, item, "changed draft", "approve") || before == lineGmailDecision(key, item, "digest", "reject") {
		t.Fatal("postback did not bind the proposal digest and decision")
	}
	item.LineUser = "different user"
	if before == lineGmailDecision(key, item, "digest", "approve") {
		t.Fatal("postback was transferable to another LINE user")
	}
}

func TestLineWebhookSignatureUsesUnmodifiedBody(t *testing.T) {
	// LINE's documented verification fixture.
	body := []byte(`{"destination":"U8e742f61d673b39c7fff3cecb7536ef0","events":[]}`)
	const secret = "8c570fa6dd201bb328f1c1eac23a96d8"
	const signature = "GhRKmvmHys4Pi8DxkF4+EayaH0OqtJtaZxgTD9fMDLs="
	if !validLineSignature(secret, signature, body) {
		t.Fatal("LINE's signature fixture was rejected")
	}
	if validLineSignature(secret, signature, append(body, '\n')) || validLineSignature(secret, "", body) {
		t.Fatal("changed or unsigned body was accepted")
	}
}
