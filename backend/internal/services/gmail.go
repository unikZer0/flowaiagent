package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/net/html"

	"flow-ai-workforce/backend/internal/repositories"
)

const gmailUserEndpoint = "https://gmail.googleapis.com/gmail/v1/users/me"
const gmailBodyLimit = 12000
const gmailSearchLimit = 10

var (
	ErrGmailScope       = errors.New("authorize full Gmail access for this connection")
	ErrGmailDisabled    = errors.New("enable Gmail API in the Google Cloud project that owns this OAuth client")
	ErrGmailUnavailable = errors.New("Gmail could not read the connected mailbox")
	ErrGmailConnection  = errors.New("connect Gmail and grant the worker permission to use the mailbox")
	ErrGmailInput       = errors.New("provide a valid Gmail query or message ID")
)

type gmailCredential struct {
	RefreshToken string
	Mailbox      string
}

func (g *GoogleOAuth) gmailProfile(ctx context.Context, token string) (string, error) {
	var profile struct {
		EmailAddress string `json:"emailAddress"`
	}
	if err := g.googleJSON(ctx, http.MethodGet, gmailUserEndpoint+"/profile?fields=emailAddress", token, nil, &profile); err != nil {
		return "", err
	}
	if profile.EmailAddress == "" {
		return "", ErrGmailUnavailable
	}
	return profile.EmailAddress, nil
}

func (g *GoogleOAuth) saveGmail(ctx context.Context, pending googleState, token googleToken) (bool, error) {
	store, ok := g.store.(gmailConnectionStore)
	if !ok {
		return false, ErrGmailConnection
	}
	mailbox, err := g.gmailProfile(ctx, token.AccessToken)
	if err != nil {
		return false, err
	}
	id := uuid.NewString()
	cleartext, err := json.Marshal(gmailCredential{RefreshToken: token.RefreshToken, Mailbox: mailbox})
	if err != nil {
		return false, err
	}
	defer clear(cleartext)
	err = store.SaveGmail(ctx, pending.Company, id, pending.Label, g.cipher.Seal(nil, nil, cleartext, googleAAD(pending.Company, id)))
	return err == nil, err
}

func (g *GoogleOAuth) gmailAccess(ctx context.Context, company, id string) (gmailCredential, string, error) {
	var credential gmailCredential
	store, ok := g.store.(gmailConnectionStore)
	if !ok {
		return credential, "", ErrGmailConnection
	}
	encrypted, err := store.GmailCredential(ctx, company, id, true)
	if errors.Is(err, repositories.ErrConnectionNotFound) {
		return credential, "", ErrGmailConnection
	}
	if err != nil {
		return credential, "", err
	}
	cleartext, err := g.cipher.Open(nil, nil, encrypted, googleAAD(company, id))
	if err != nil {
		return credential, "", err
	}
	defer clear(cleartext)
	if err := json.Unmarshal(cleartext, &credential); err != nil || credential.RefreshToken == "" || credential.Mailbox == "" {
		return credential, "", ErrGmailConnection
	}
	token, err := g.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {credential.RefreshToken}})
	if err != nil {
		return credential, "", err
	}
	if token.Scope != "" && !containsGoogleScope(strings.Fields(token.Scope), gmailFullScope) {
		return credential, "", ErrGmailScope
	}
	return credential, token.AccessToken, nil
}

func (g *GoogleOAuth) TestGmail(ctx context.Context, company, id string) (Connection, error) {
	store, ok := g.store.(gmailConnectionStore)
	if !ok {
		return Connection{}, ErrGmailConnection
	}
	entry, err := store.GmailMetadata(ctx, company, id)
	if err != nil {
		return Connection{}, err
	}
	credential, token, err := g.gmailAccess(ctx, company, id)
	if err != nil {
		return Connection{}, err
	}
	mailbox, err := g.gmailProfile(ctx, token)
	if err != nil {
		return Connection{}, err
	}
	if !strings.EqualFold(credential.Mailbox, mailbox) {
		return Connection{}, ErrGmailConnection
	}
	return connectionMetadata(entry), nil
}

type gmailMessageRef struct {
	ID       string `json:"id"`
	ThreadID string `json:"threadId"`
}

type gmailSearchResult struct {
	Messages []gmailLink `json:"messages"`
	HasMore  bool        `json:"has_more"`
}

type gmailLink struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

func (m gmailMessageRef) link(mailbox string) gmailLink {
	params := url.Values{"authuser": {mailbox}}
	return gmailLink{ID: m.ID, URL: "https://mail.google.com/mail/u/?" + params.Encode() + "#all/" + m.ThreadID}
}

func (g *GoogleOAuth) searchGmail(ctx context.Context, company, id, query string) (gmailSearchResult, error) {
	query = strings.TrimSpace(query)
	if !utf8.ValidString(query) || len(query) > 500 || strings.ContainsAny(query, "\r\n\x00") {
		return gmailSearchResult{}, ErrGmailInput
	}
	credential, token, err := g.gmailAccess(ctx, company, id)
	if err != nil {
		return gmailSearchResult{}, err
	}
	fields := url.Values{"q": {query}, "maxResults": {strconv.Itoa(gmailSearchLimit)}, "fields": {"messages(id,threadId),nextPageToken"}}
	var page struct {
		Messages      []gmailMessageRef
		NextPageToken string
	}
	if err := g.googleJSON(ctx, http.MethodGet, gmailUserEndpoint+"/messages?"+fields.Encode(), token, nil, &page); err != nil {
		return gmailSearchResult{}, err
	}
	result := gmailSearchResult{Messages: make([]gmailLink, 0, min(len(page.Messages), gmailSearchLimit)), HasMore: page.NextPageToken != "" || len(page.Messages) > gmailSearchLimit}
	for _, message := range page.Messages[:min(len(page.Messages), gmailSearchLimit)] {
		if validGoogleID(message.ID) && validGoogleID(message.ThreadID) {
			result.Messages = append(result.Messages, message.link(credential.Mailbox))
		}
	}
	return result, nil
}

type gmailPart struct {
	MimeType string
	Filename string
	Headers  []struct{ Name, Value string }
	Parts    []gmailPart
	Body     struct{ Data string }
}

type gmailMessage struct {
	gmailLink
	Subject    string `json:"subject"`
	From       string `json:"from"`
	To         string `json:"to"`
	ReceivedAt string `json:"received_at"`
	Text       string `json:"text"`
	Truncated  bool   `json:"truncated"`
}

func (g *GoogleOAuth) readGmail(ctx context.Context, company, connection, messageID string) (gmailMessage, error) {
	if !validGoogleID(messageID) {
		return gmailMessage{}, ErrGmailInput
	}
	credential, token, err := g.gmailAccess(ctx, company, connection)
	if err != nil {
		return gmailMessage{}, err
	}
	var message struct {
		gmailMessageRef
		InternalDate string
		Snippet      string
		Payload      gmailPart
	}
	if err := g.googleJSON(ctx, http.MethodGet, gmailUserEndpoint+"/messages/"+messageID+"?format=full", token, nil, &message); err != nil {
		return gmailMessage{}, err
	}
	if message.ID != messageID || !validGoogleID(message.ThreadID) {
		return gmailMessage{}, ErrGmailUnavailable
	}
	body, truncated := message.Payload.text()
	if strings.TrimSpace(body) == "" {
		body = message.Snippet
		truncated = body != ""
	}
	result := gmailMessage{gmailLink: message.link(credential.Mailbox), Text: body, Truncated: truncated}
	if millis, err := strconv.ParseInt(message.InternalDate, 10, 64); err == nil {
		result.ReceivedAt = time.UnixMilli(millis).UTC().Format(time.RFC3339)
	}
	for _, header := range message.Payload.Headers {
		switch strings.ToLower(header.Name) {
		case "subject":
			result.Subject = boundedGmailText(header.Value, 1000)
		case "from":
			result.From = boundedGmailText(header.Value, 1000)
		case "to":
			result.To = boundedGmailText(header.Value, 1000)
		}
	}
	return result, nil
}

func (part gmailPart) text() (string, bool) {
	var plain, fallback []string
	part.collectText(&plain, &fallback)
	if len(plain) == 0 {
		plain = fallback
	}
	text := strings.TrimSpace(strings.Join(plain, "\n\n"))
	return boundedGmailText(text, gmailBodyLimit), len(text) > gmailBodyLimit
}

func (part gmailPart) collectText(plain, fallback *[]string) {
	if part.Filename != "" || strings.EqualFold(part.MimeType, "message/rfc822") {
		return
	}
	for _, header := range part.Headers {
		if strings.EqualFold(header.Name, "Content-Disposition") && strings.HasPrefix(strings.ToLower(strings.TrimSpace(header.Value)), "attachment") {
			return
		}
	}
	switch strings.ToLower(part.MimeType) {
	case "text/plain", "text/html":
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(part.Body.Data, "="))
		if err != nil || len(raw) == 0 {
			return
		}
		if part.MimeType == "text/plain" {
			*plain = append(*plain, strings.ToValidUTF8(string(raw), "�"))
		} else {
			*fallback = append(*fallback, gmailHTMLText(string(raw)))
		}
	default:
		for _, child := range part.Parts {
			child.collectText(plain, fallback)
		}
	}
}

func boundedGmailText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}

func gmailHTMLText(body string) string {
	var text strings.Builder
	tokens := html.NewTokenizer(strings.NewReader(body))
	for suppressed := ""; ; {
		switch tokens.Next() {
		case html.ErrorToken:
			return text.String()
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := tokens.TagName()
			switch string(name) {
			case "script", "style":
				suppressed = string(name)
			case "br", "p", "div", "li", "tr":
				if suppressed == "" {
					text.WriteByte('\n')
				}
			}
		case html.EndTagToken:
			name, _ := tokens.TagName()
			if string(name) == suppressed {
				suppressed = ""
			}
		case html.TextToken:
			if suppressed == "" {
				text.Write(tokens.Text())
			}
		}
	}
}
