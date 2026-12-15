package services

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"unicode/utf8"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"

	"github.com/redis/go-redis/v9"
)

const transcriptLimit = 12

func sessionIndex(company, member, id string) string {
	return "flow:session:index:" + company + ":" + member + ":" + id
}
func transcriptKey(item repositories.ClaimedExecution) string {
	return "flow:session:context:" + item.CompanyID + ":" + item.MemberID + ":" + item.AgentID + ":" + item.SessionID
}

func (s *DemoChat) beginSession(ctx context.Context, item repositories.ClaimedExecution) error {
	body, err := json.Marshal(models.ChatSession{ID: item.SessionID, ExpiresAt: time.Now().UTC().Add(demoChatTTL), Messages: []models.ChatMessage{}})
	if err != nil {
		return err
	}
	_, err = s.cache.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.SetNX(ctx, transcriptKey(item), body, demoChatTTL)
		pipe.Set(ctx, sessionIndex(item.CompanyID, item.MemberID, item.SessionID), item.AgentID, demoChatTTL)
		return nil
	})
	return err
}

func (s *DemoChat) readSession(ctx context.Context, item repositories.ClaimedExecution) (models.ChatSession, error) {
	var stored models.ChatSession
	raw, err := s.cache.Get(ctx, transcriptKey(item)).Bytes()
	if errors.Is(err, redis.Nil) {
		return stored, ErrChatSession
	}
	if err != nil {
		return stored, err
	}
	err = json.Unmarshal(raw, &stored)
	return stored, err
}

var refreshTranscript = redis.NewScript(`if redis.call('EXISTS',KEYS[1]) == 0 then return 0 end
redis.call('SET',KEYS[1],ARGV[1],'EX',ARGV[2])
redis.call('SET',KEYS[2],ARGV[3],'EX',ARGV[2])
return 1`)

func (s *DemoChat) remember(ctx context.Context, item repositories.ClaimedExecution, session models.ChatSession, user, reply string) {
	if item.SessionID == "" || reply == "" {
		return
	}
	session.Messages = append(session.Messages, models.ChatMessage{Role: "user", Text: boundedSessionText(user)}, models.ChatMessage{Role: "assistant", Text: boundedSessionText(reply)})
	s.saveTranscript(ctx, item, session)
}

func (s *DemoChat) rememberApprovalReply(ctx context.Context, item repositories.ClaimedExecution, reply string) {
	if item.SessionID == "" || reply == "" {
		return
	}
	session, err := s.readSession(ctx, item)
	if err != nil {
		return
	}
	last := len(session.Messages) - 1
	if last >= 0 && session.Messages[last].Role == "assistant" {
		combined := session.Messages[last].Text + "\n\n" + reply
		if len(combined) > 8000 {
			combined = reply
		}
		session.Messages[last].Text = boundedSessionText(combined)
	} else {
		session.Messages = append(session.Messages, models.ChatMessage{Role: "assistant", Text: boundedSessionText(reply)})
	}
	s.saveTranscript(ctx, item, session)
}

func (s *DemoChat) saveTranscript(ctx context.Context, item repositories.ClaimedExecution, session models.ChatSession) {
	if len(session.Messages) > transcriptLimit {
		session.Messages = session.Messages[len(session.Messages)-transcriptLimit:]
	}
	session.ExpiresAt = time.Now().UTC().Add(demoChatTTL)
	value, err := json.Marshal(session)
	if err == nil {
		_ = refreshTranscript.Run(ctx, s.cache, []string{transcriptKey(item), sessionIndex(item.CompanyID, item.MemberID, item.SessionID)}, value, int(demoChatTTL.Seconds()), item.AgentID).Err()
	}
}

func boundedSessionText(text string) string {
	if len(text) <= 8000 {
		return text
	}
	end := 8000
	for !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end]
}

func (s *DemoChat) Session(ctx context.Context, bearer, id string, clear bool) (models.ChatSession, error) {
	member, err := s.auth.sessionMember(ctx, bearer, false)
	if err != nil {
		return models.ChatSession{}, err
	}
	index := sessionIndex(member.Company.ID, member.ID, id)
	agent, err := s.cache.Get(ctx, index).Result()
	if errors.Is(err, redis.Nil) {
		return models.ChatSession{}, ErrChatSession
	}
	if err != nil {
		return models.ChatSession{}, err
	}
	item := repositories.ClaimedExecution{CompanyID: member.Company.ID, MemberID: member.ID, AgentID: agent, SessionID: id}
	if clear {
		return models.ChatSession{}, s.cache.Del(ctx, transcriptKey(item), index).Err()
	}
	return s.readSession(ctx, item)
}
