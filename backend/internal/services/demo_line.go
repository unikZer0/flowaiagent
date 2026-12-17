package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"flow-ai-workforce/backend/internal/repositories"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

var (
	ErrLineSignature   = errors.New("invalid LINE webhook signature")
	ErrLinePayload     = errors.New("invalid LINE webhook payload")
	ErrLineUnavailable = errors.New("LINE could not verify the channel access token")
	ErrLineLinkExpired = errors.New("this link expired. Send connect to your bot for a new link")
)

type Line struct {
	Auth         *DemoAuth
	Store        repositories.DemoLine
	Chat         *DemoChat
	Connections  *DemoConnections
	PublicOrigin string
}

type lineCredential struct{ Secret, Token string }

type lineLink struct {
	Connection, User, Token string
}

func (s Line) Create(ctx context.Context, company, key, label, secret, token string) (Connection, error) {
	label = strings.TrimSpace(label)
	if label == "" || utf8.RuneCountInString(label) > 200 || len(secret) < 16 || len(secret) > 256 ||
		len(token) < 16 || len(token) > 4096 || strings.ContainsAny(secret+token, "\r\n\t ") {
		return Connection{}, ErrLinePayload
	}
	id := uuid.NewString()
	plain, err := json.Marshal(lineCredential{secret, token})
	if err != nil {
		return Connection{}, err
	}
	defer clear(plain)
	digest := hmac.New(sha256.New, s.Connections.requestKey)
	digest.Write([]byte("line\x00" + label + "\x00"))
	digest.Write(plain)
	ciphertext := s.Connections.credentials.Seal(nil, nil, plain, []byte(company+":"+id))
	item, err := s.Store.Create(ctx, company, id, label, key, ciphertext, digest.Sum(nil))
	return connectionMetadata(item), err
}

func (s Line) credentials(ctx context.Context, id string, connected bool) (string, lineCredential, error) {
	var result lineCredential
	company, ciphertext, err := s.Store.Credential(ctx, id, connected)
	if err != nil {
		return "", result, err
	}
	plain, err := s.Connections.credentials.Open(nil, nil, ciphertext, []byte(company+":"+id))
	if err != nil {
		return "", result, err
	}
	defer clear(plain)
	err = json.Unmarshal(plain, &result)
	return company, result, err
}

func (s Line) Test(ctx context.Context, company, id string) (Connection, error) {
	owner, credential, err := s.credentials(ctx, id, false)
	if err != nil {
		return Connection{}, err
	}
	if owner != company {
		return Connection{}, repositories.ErrConnectionNotFound
	}
	status, err := lineRequest(ctx, http.MethodGet, "/v2/bot/info", credential.Token, "", nil, nil)
	if err != nil || (status != 200 && status != 401 && status != 403) {
		return Connection{}, ErrLineUnavailable
	}
	entry, err := s.Store.Verify(ctx, company, id, status == 200)
	return connectionMetadata(entry), err
}

func (s Line) Connect(ctx context.Context, bearer, challenge, agent string) (string, error) {
	member, err := s.Auth.sessionMember(ctx, bearer, true)
	if err != nil {
		return "", err
	}
	if len(challenge) != 26 {
		return "", ErrLineLinkExpired
	}
	raw, err := s.Chat.cache.Get(ctx, "flow:line-link:"+challenge).Bytes()
	if errors.Is(err, redis.Nil) {
		return "", ErrLineLinkExpired
	}
	if err != nil {
		return "", err
	}
	var link lineLink
	if err := json.Unmarshal(raw, &link); err != nil {
		return "", err
	}
	nonce := rand.Text()
	digest := sha256.Sum256([]byte(nonce))
	if err := s.Store.IssueNonce(ctx, member.Company.ID, member.ID, agent, link.Connection, link.User, digest[:]); err != nil {
		return "", err
	}
	params := url.Values{"linkToken": {link.Token}, "nonce": {nonce}}
	return "https://access.line.me/dialog/bot/accountLink?" + params.Encode(), nil
}

type lineWebhook struct {
	Events *[]lineEvent `json:"events"`
}

type lineEvent struct {
	ID         string `json:"webhookEventId"`
	ReplyToken string `json:"replyToken"`
	Type, Mode string
	Source     struct {
		Type   string
		UserID string `json:"userId"`
	}
	Message  struct{ Type, Text string }
	Link     struct{ Result, Nonce string }
	Postback struct{ Data string }
}

func validLineSignature(secret, signature string, raw []byte) bool {
	received, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	digest := hmac.New(sha256.New, []byte(secret))
	digest.Write(raw)
	return hmac.Equal(received, digest.Sum(nil))
}

func (s Line) Receive(ctx context.Context, id, signature string, raw []byte) error {
	company, credentials, err := s.credentials(ctx, id, true)
	if err != nil {
		return err
	}
	if !validLineSignature(credentials.Secret, signature, raw) {
		return ErrLineSignature
	}
	var webhook lineWebhook
	if json.Unmarshal(raw, &webhook) != nil || webhook.Events == nil {
		return ErrLinePayload
	}
	for _, event := range *webhook.Events {
		if event.Mode != "active" || event.Source.Type != "user" ||
			!validLineUser(event.Source.UserID) || event.ID == "" || len(event.ID) > 128 {
			continue
		}
		if err := s.accept(ctx, company, id, credentials.Token, event); err != nil {
			return err
		}
	}
	return nil
}

func validLineUser(user string) bool {
	if len(user) != 33 || user[0] != 'U' {
		return false
	}
	_, err := hex.DecodeString(user[1:])
	return err == nil
}

func (s Line) accept(ctx context.Context, company, id, token string, event lineEvent) error {
	user := event.Source.UserID
	if event.Type == "postback" {
		if strings.HasPrefix(event.Postback.Data, "schedule:") {
			return s.acceptSchedulePostback(ctx, company, id, token, event)
		}
		return s.acceptGmailPostback(ctx, company, id, token, event)
	}
	if event.Type == "accountLink" {
		if event.Link.Result != "ok" || len(event.Link.Nonce) != 26 {
			return nil
		}
		digest := sha256.Sum256([]byte(event.Link.Nonce))
		err := s.Store.Bind(ctx, company, id, user, digest[:])
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, repositories.ErrAgentEntitlement) {
			return nil
		}
		if err != nil {
			return err
		}
		messages := lineSuggestionCard([]any{map[string]string{"type": "text", "text": "LINE is connected to Flow. Send a task to your worker, or send disconnect to unlink."}}, []string{
			"วันนี้มีเรื่องอะไรที่ควรจัดการก่อน?",
			"สัปดาห์นี้มีความเสี่ยงอะไรที่ควรจับตา?",
			"มีเรื่องไหนที่ต้องให้ผมตัดสินใจ?",
		})
		return lineReply(ctx, token, event.ReplyToken, messages...)
	}
	if event.Type != "message" || event.Message.Type != "text" {
		return nil
	}
	input := strings.TrimSpace(event.Message.Text)
	if strings.EqualFold(input, "disconnect") {
		if err := s.Store.Unlink(ctx, id, user); err != nil {
			return err
		}
		return lineReply(ctx, token, event.ReplyToken, map[string]string{"type": "text", "text": "LINE disconnected from Flow. Send connect to link again."})
	}
	memberID, agent, err := s.Store.Binding(ctx, id, user)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && strings.EqualFold(input, "connect")) {
		return s.offerLink(ctx, id, token, event)
	}
	if err != nil {
		return err
	}
	member, err := s.Auth.activeMember(ctx, memberID, true)
	if errors.Is(err, ErrDemoUnauthorized) || errors.Is(err, ErrDemoForbidden) {
		return nil
	}
	if err != nil {
		return err
	}
	if member.Company.ID != company {
		return nil
	}
	row := repositories.ClaimedExecution{CompanyID: company, MemberID: memberID, AgentID: agent, LineConnection: id, LineUser: user}
	row.SessionID = uuid.NewSHA1(uuid.NameSpaceOID, []byte(strings.Join([]string{"flow:line-session", company, memberID, agent, id, user}, ":"))).String()
	if strings.EqualFold(input, "clear context") {
		if err := s.Chat.cache.Del(ctx, transcriptKey(row), sessionIndex(company, memberID, row.SessionID)).Err(); err != nil {
			return err
		}
		return lineReply(ctx, token, event.ReplyToken, map[string]string{"type": "text", "text": "Conversation context cleared. Confirmed assignments are still saved."})
	}
	if raw, ok := strings.CutPrefix(input, "confirm schedule "); ok {
		taskID, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			return nil
		}
		return s.queueLineScheduleConfirmation(ctx, repositories.ClaimedExecution{ID: taskID.String(), CompanyID: company, MemberID: memberID, AgentID: agent, LineConnection: id, LineUser: user})
	}
	key := hmac.New(sha256.New, s.Connections.requestKey)
	key.Write([]byte("line:event:" + id + ":" + event.ID))
	_, err = s.Chat.submit(ctx, row, "line:"+base64.RawURLEncoding.EncodeToString(key.Sum(nil)), input)
	if errors.Is(err, ErrChatInput) || errors.Is(err, repositories.ErrAgentEntitlement) ||
		errors.Is(err, repositories.ErrExecutionAgentInactive) || errors.Is(err, repositories.ErrConnectionNotFound) {
		return nil
	}
	return err
}

func (s Line) offerLink(ctx context.Context, id, token string, event lineEvent) error {
	origin, err := url.Parse(s.PublicOrigin)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil {
		return lineReply(ctx, token, event.ReplyToken, map[string]string{"type": "text", "text": "Ask your Flow administrator to configure the public HTTPS URL."})
	}
	var issued struct {
		Token string `json:"linkToken"`
	}
	status, err := lineRequest(ctx, http.MethodPost, "/v2/bot/user/"+event.Source.UserID+"/linkToken", token, "", nil, &issued)
	if err != nil {
		return err
	}
	if status == 400 || status == 404 {
		return lineReply(ctx, token, event.ReplyToken, map[string]string{"type": "text", "text": "Add this bot as a friend, then send connect again."})
	}
	if status != 200 || issued.Token == "" {
		return ErrLineUnavailable
	}
	challenge := rand.Text()
	raw, err := json.Marshal(lineLink{Connection: id, User: event.Source.UserID, Token: issued.Token})
	if err != nil {
		return err
	}
	if err := s.Chat.cache.Set(ctx, "flow:line-link:"+challenge, raw, 10*time.Minute).Err(); err != nil {
		return err
	}
	link := (&url.URL{Scheme: "https", Host: origin.Host, Path: "/", Fragment: "line-connect=" + challenge}).String()
	template := map[string]any{"type": "buttons", "text": "Connect this LINE account to your Flow worker. Send disconnect any time to unlink.",
		"actions": []map[string]string{{"type": "uri", "label": "Connect to Flow", "uri": link}}}
	return lineReply(ctx, token, event.ReplyToken, map[string]any{"type": "template", "altText": "Connect to Flow", "template": template})
}

func lineReply(ctx context.Context, token, reply string, messages ...any) error {
	if reply == "" {
		return nil
	}
	payload, err := json.Marshal(map[string]any{"replyToken": reply, "messages": messages})
	if err != nil {
		return err
	}
	status, err := lineRequest(ctx, http.MethodPost, "/v2/bot/message/reply", token, "", payload, nil)
	if err != nil {
		return err
	}
	if status == 200 || status == 400 {
		return nil
	} // A redelivery may carry an already consumed reply token.
	return ErrLineUnavailable
}

func (s Line) Work(ctx context.Context) {
	go s.workLineScheduleConfirmations(ctx)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			step, cancel := context.WithTimeout(ctx, 12*time.Second)
			s.deliver(step)
			cancel()
		}
	}
}

func (s Line) deliver(ctx context.Context) {
	item, status, link, code, err := s.Store.ClaimDelivery(ctx)
	if err != nil {
		return
	}
	company, credentials, err := s.credentials(ctx, item.LineConnection, true)
	if err != nil || company != item.CompanyID {
		return
	}
	member, worker, err := s.Store.Binding(ctx, item.LineConnection, item.LineUser)
	if err != nil || member != item.MemberID || worker != item.AgentID {
		return
	}
	current, err := s.Auth.activeMember(ctx, item.MemberID, true)
	if err != nil || current.Company.ID != company {
		return
	}
	reply := ""
	var messages []any
	retryKey := item.ID
	if status == "waiting_for_approval" {
		retryKey = uuid.NewSHA1(uuid.NameSpaceOID, []byte("flow:gmail-approval-line:"+item.ID)).String()
		messages, err = s.gmailApprovalCard(ctx, item)
		if err != nil {
			return
		}
	}
	if status == "waiting_for_information" {
		proposal, proposalErr := s.Chat.taskProposal(ctx, item.CompanyID, item.MemberID, item.ID)
		if proposalErr == nil && proposal.Task.AgentID == item.AgentID && proposal.Task.LineConnection == item.LineConnection && proposal.Task.LineUser == item.LineUser {
			messages = s.lineScheduleCard(item, proposal)
		}
	}
	if status == "completed" || status == "waiting_for_information" {
		reply, err = s.Chat.cache.Get(ctx, chatCacheKey("reply", item)).Result()
		if err != nil && !errors.Is(err, redis.Nil) {
			return
		}
	}
	var questions []string
	if status == "completed" && item.TaskID == "" {
		reply, questions = splitLineSuggestions(reply)
	}
	if reply == "" {
		reply = "Run " + item.ID + " finished with status " + status + "."
		if code != "" {
			reply += " (" + code + ")"
		}
	}
	if link != "" && !strings.Contains(limitLineText(reply, 5000), link) {
		reply = limitLineText(reply, 4500) + "\n\n" + link
	}
	if len(messages) == 0 {
		messages = lineTextMessages(reply)
		messages = lineSuggestionCard(messages, questions)
	}
	payload, _ := json.Marshal(map[string]any{"to": item.LineUser, "messages": messages})
	httpStatus, err := lineRequest(ctx, http.MethodPost, "/v2/bot/message/push", credentials.Token, retryKey, payload, nil)
	switch {
	case err != nil:
	case httpStatus == 200 || httpStatus == 409:
		_ = s.Store.FinishDeliveryState(ctx, item.ID, status, "")
	case httpStatus >= 400 && httpStatus < 500 && httpStatus != 429:
		_ = s.Store.FinishDeliveryState(ctx, item.ID, status, fmt.Sprintf("LINE_HTTP_%d", httpStatus))
	}
}

var lineMarkdownLink = regexp.MustCompile(`\[([^\[\]\n]+)\]\((https?://[^\s)]+)\)`)

func lineTextMessages(reply string) []any {
	reply = lineMarkdownLink.ReplaceAllString(reply, "${1}\n${2}\n")
	reply = strings.NewReplacer("**", "", "__", "").Replace(reply)
	reply = strings.TrimSpace(reply)
	// Reserve one slot in LINE's five-message push for the suggestion card.
	const shortLimit = 550
	const maxMessages = 4
	messages := make([]any, 0, maxMessages)
	for reply != "" && len(messages) < maxMessages {
		chunk := limitLineText(reply, shortLimit)
		if len(messages) == maxMessages-1 {
			chunk = limitLineText(reply, 5000)
		} else if len(chunk) < len(reply) {
			if split := strings.LastIndexByte(chunk, '\n'); split > 0 {
				chunk = chunk[:split]
			} else if split := strings.LastIndexByte(chunk, ' '); split > 0 {
				chunk = chunk[:split]
			} else if end := strings.IndexAny(reply, " \t\n"); end > len(chunk) && end <= len(limitLineText(reply, 5000)) {
				chunk = reply[:end]
			}
		}
		messages = append(messages, map[string]string{"type": "text", "text": strings.TrimSpace(chunk)})
		reply = strings.TrimSpace(reply[len(chunk):])
	}
	return messages
}

func splitLineSuggestions(reply string) (string, []string) {
	lines := strings.Split(strings.TrimSpace(reply), "\n")
	end := len(lines)
	for end > 0 && strings.HasPrefix(strings.TrimSpace(lines[end-1]), "FOLLOW_UP: ") {
		end--
	}
	questions := make([]string, 0, 3)
	for _, line := range lines[end:] {
		question := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "FOLLOW_UP: "))
		if question != "" && limitLineText(question, 300) == question {
			questions = append(questions, question)
		}
		if len(questions) == 3 {
			break
		}
	}
	return strings.TrimSpace(strings.Join(lines[:end], "\n")), questions
}

func lineSuggestionCard(messages []any, questions []string) []any {
	if len(questions) == 0 {
		return messages
	}
	rows := make([]map[string]any, 0, len(questions))
	for _, question := range questions {
		rows = append(rows, map[string]any{
			"type": "box", "layout": "vertical", "paddingAll": "12px",
			"backgroundColor": "#F5F1E8", "cornerRadius": "8px",
			"contents": []map[string]any{{
				"type": "text", "text": question, "wrap": true, "size": "sm", "color": "#262019",
			}},
			"action": map[string]string{"type": "message", "label": "ส่งคำถาม", "text": question},
		})
	}
	return lineReviewCard("คำถามแนะนำ", []string{"แตะเพื่อส่งคำถาม"}, messages, rows...)
}

func limitLineText(text string, limit int) string {
	units := 0
	for i, r := range text {
		units++
		if r > 0xffff {
			units++
		}
		if units > limit {
			return text[:i]
		}
	}
	return text
}

func lineRequest(ctx context.Context, method, path, token, retryKey string, body []byte, result any) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, "https://api.line.me"+path, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	if retryKey != "" {
		request.Header.Set("X-Line-Retry-Key", retryKey)
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("LINE API request failed: %w", err)
	}
	defer response.Body.Close()
	if result != nil && response.StatusCode == 200 {
		if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(result); err != nil {
			return 0, err
		}
	}
	if response.StatusCode == 409 && response.Header.Get("X-Line-Accepted-Request-Id") == "" {
		return 0, errors.New("LINE retry could not be verified")
	}
	return response.StatusCode, nil
}
