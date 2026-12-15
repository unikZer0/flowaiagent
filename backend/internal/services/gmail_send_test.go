package services

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"

	"flow-ai-workforce/backend/internal/models"
)

func TestGmailWireMessagePreservesApprovedContent(t *testing.T) {
	draft := models.GmailDraft{To: []string{"recipient@example.invalid"}, Subject: "สวัสดี", Body: "Line one\nLine two"}
	encoded, err := gmailWireMessage("sender@example.invalid", draft)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	if err != nil || subject != draft.Subject || message.Header.Get("To") != "<recipient@example.invalid>" {
		t.Fatal("the MIME headers differ from the approved email")
	}
	body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	if err != nil || strings.ReplaceAll(string(body), "\r\n", "\n") != draft.Body {
		t.Fatal("the MIME body differs from the approved email")
	}
	draft.To = []string{"recipient@example.invalid\r\nBcc: second@example.invalid"}
	if _, err := gmailWireMessage("sender@example.invalid", draft); err == nil {
		t.Fatal("recipient header injection was accepted")
	}
}
