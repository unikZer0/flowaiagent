package services

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"

	"github.com/redis/go-redis/v9"
	"github.com/robfig/cron/v3"
)

var ErrTaskInput = errors.New("provide a future one-time date or five-field cron schedule in the workspace timezone")
var ErrTaskStorage = errors.New("the assignment requires private customer-owned Google Drive storage")

const taskProposalTTL = 30 * time.Minute

var taskCron = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
var relativeSchedulePattern = regexp.MustCompile(`(?i)\bin\s+([1-9][0-9]{0,3}|one|an?)\s*(seconds?|secs?|minutes?|mins?|hours?|hrs?)\b`)

type scheduleProposal struct {
	Title        string `json:"title"`
	Instructions string `json:"instructions"`
	Kind         string `json:"kind"`
	Cron         string `json:"cron"`
	RunAt        string `json:"run_at"`
	delaySeconds int
}

func requestedScheduleDelay(text string) int {
	match := relativeSchedulePattern.FindStringSubmatch(text)
	if match == nil {
		return 0
	}
	amount, err := strconv.Atoi(match[1])
	if err != nil {
		amount = 1
	}
	switch strings.ToLower(match[2])[0] {
	case 'm':
		amount *= 60
	case 'h':
		amount *= 3600
	}
	return amount
}

func (p scheduleProposal) withRelativeDelay(delay int) scheduleProposal {
	if delay > 0 {
		p.Kind, p.Cron, p.RunAt, p.delaySeconds = "once", "", "", delay
	}
	return p
}

type savedTaskProposal struct {
	Task         models.Task
	Instructions string
}

func scheduleNext(s models.Schedule, now time.Time) (*time.Time, error) {
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil || s.Timezone == "" || s.Timezone == "Local" {
		return nil, ErrTaskInput
	}
	switch s.Kind {
	case "once":
		if s.RunAt == nil || !s.RunAt.After(now) || s.Cron != "" {
			return nil, ErrTaskInput
		}
		next := s.RunAt.UTC()
		return &next, nil
	case "recurring":
		if s.RunAt != nil || len(strings.Fields(s.Cron)) != 5 || len(s.Cron) > 128 || strings.Contains(s.Cron, "=") {
			return nil, ErrTaskInput
		}
		pattern, err := taskCron.Parse(s.Cron)
		if err != nil {
			return nil, ErrTaskInput
		}
		next := pattern.Next(now.In(loc)).UTC()
		if next.IsZero() {
			return nil, ErrTaskInput
		}
		return &next, nil
	}
	return nil, ErrTaskInput
}

func typedSchedule(input scheduleProposal, timezone string, now time.Time) (models.Schedule, *time.Time, error) {
	s := models.Schedule{Kind: input.Kind, Cron: strings.TrimSpace(input.Cron), Timezone: timezone}
	if input.delaySeconds > 0 {
		next := now.UTC().Add(time.Duration(input.delaySeconds) * time.Second)
		s.RunAt = &next
	}
	if input.RunAt != "" {
		date, err := time.Parse(time.RFC3339, input.RunAt)
		if err != nil {
			return s, nil, ErrTaskInput
		}
		utc := date.UTC()
		s.RunAt = &utc
	}
	next, err := scheduleNext(s, now)
	return s, next, err
}

func proposalKey(company, member, id string) string {
	return "flow:task:proposal:" + company + ":" + member + ":" + id
}

func (s *DemoChat) saveTaskProposal(ctx context.Context, item repositories.ClaimedExecution, proposal scheduleProposal) (models.Task, error) {
	member, err := s.auth.activeMember(ctx, item.MemberID, true)
	if err != nil {
		return models.Task{}, err
	}
	schedule, next, err := typedSchedule(proposal, member.Company.Timezone, time.Now())
	if err != nil {
		return models.Task{}, err
	}
	title := strings.TrimSpace(proposal.Title)
	instructions := strings.TrimSpace(proposal.Instructions)
	limit := 12000
	if item.LineConnection != "" {
		limit = 2500
	}
	if title == "" || len([]rune(title)) > 200 || instructions == "" || len(instructions) > limit || strings.ContainsRune(instructions, 0) {
		return models.Task{}, ErrTaskInput
	}
	agent, err := s.engine.agents.Get(ctx, item.CompanyID, item.AgentID)
	if err != nil || !agent.Active {
		return models.Task{}, repositories.ErrExecutionAgentInactive
	}
	if s.engine.google == nil {
		return models.Task{}, ErrTaskStorage
	}
	drive := ""
	for _, id := range agent.ConnectionIDs {
		if _, err := s.engine.google.DriveAccess(ctx, item.CompanyID, id); err == nil {
			drive = id
			break
		}
	}
	if drive == "" {
		return models.Task{}, ErrTaskStorage
	}
	task := models.Task{TaskInput: models.TaskInput{AgentID: item.AgentID, Title: title, InstructionRef: item.ID, Schedule: schedule},
		ID: item.ID, Status: "pending_confirmation", NextRunAt: next, Version: 1, DelayAfterConfirmationSeconds: proposal.delaySeconds}
	raw, err := json.Marshal(struct {
		Task                                          models.Task
		Instructions, Drive, LineConnection, LineUser string
	}{task, instructions, drive, item.LineConnection, item.LineUser})
	if err == nil {
		err = s.cache.Set(ctx, proposalKey(item.CompanyID, item.MemberID, item.ID), raw, taskProposalTTL).Err()
	}
	return task, err
}

func (s *DemoChat) taskProposal(ctx context.Context, company, member, id string) (savedTaskProposal, error) {
	var p savedTaskProposal
	raw, err := s.cache.Get(ctx, proposalKey(company, member, id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return p, repositories.ErrTaskMissing
	}
	if err != nil {
		return p, err
	}
	var stored struct {
		Task                                          models.Task
		Instructions, Drive, LineConnection, LineUser string
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		return p, err
	}
	stored.Task.CompanyID, stored.Task.MemberID, stored.Task.DriveID = company, member, stored.Drive
	stored.Task.ProposedInstructions = stored.Instructions
	stored.Task.LineConnection, stored.Task.LineUser = stored.LineConnection, stored.LineUser
	return savedTaskProposal{stored.Task, stored.Instructions}, nil
}

func (s *DemoChat) Task(ctx context.Context, bearer, id string) (models.Task, error) {
	member, err := s.auth.sessionMember(ctx, bearer, false)
	if err != nil {
		return models.Task{}, err
	}
	return s.taskForMember(ctx, member.Company.ID, member.ID, id)
}

func (s *DemoChat) taskForMember(ctx context.Context, company, member, id string) (models.Task, error) {
	t, err := s.store.Task(ctx, company, member, id)
	if !errors.Is(err, repositories.ErrTaskMissing) {
		return t, err
	}
	p, err := s.taskProposal(ctx, company, member, id)
	return p.Task, err
}

func (s *DemoChat) Tasks(ctx context.Context, bearer string, limit, offset int) ([]models.Task, int, error) {
	member, err := s.auth.sessionMember(ctx, bearer, false)
	if err != nil {
		return nil, 0, err
	}
	return s.store.Tasks(ctx, member.Company.ID, member.ID, limit, offset)
}

func (s *DemoChat) ConfirmTask(ctx context.Context, company, member, id string, version int64) (models.Task, error) {
	t, err := s.store.Task(ctx, company, member, id)
	if err == nil {
		if t.Status == "active" && version == 1 {
			return t, nil
		}
		return s.transitionStoredTask(ctx, t, "confirm", version)
	}
	if !errors.Is(err, repositories.ErrTaskMissing) || version != 1 {
		return t, err
	}
	p, err := s.taskProposal(ctx, company, member, id)
	if err != nil {
		return t, err
	}
	next := p.Task.NextRunAt
	if p.Task.DelayAfterConfirmationSeconds == 0 {
		next, err = scheduleNext(p.Task.Schedule, time.Now())
		if err != nil {
			return t, err
		}
		if !next.Equal(*p.Task.NextRunAt) {
			return t, ErrTaskInput
		}
	}
	owner, err := s.auth.activeMember(ctx, member, true)
	if err != nil || owner.Company.ID != company {
		return t, ErrDemoForbidden
	}
	chosen, err := s.engine.agents.Get(ctx, company, p.Task.AgentID)
	if err != nil || !chosen.Active {
		return t, repositories.ErrExecutionAgentInactive
	}
	lock := proposalKey(company, member, id) + ":confirm"
	acquired, err := s.cache.SetNX(ctx, lock, "confirmed", 2*time.Minute).Result()
	if err != nil {
		return t, err
	}
	if !acquired {
		return t, repositories.ErrTaskState
	}
	defer s.cache.Del(context.WithoutCancel(ctx), lock)
	if existing, err := s.store.Task(ctx, company, member, id); err == nil {
		return existing, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	p.Task.FileID, err = s.writeTaskInstructions(ctx, p.Task, p.Instructions)
	if err != nil {
		return t, err
	}
	digest := sha256.Sum256([]byte(p.Instructions))
	p.Task.Digest = hex.EncodeToString(digest[:])
	if delay := p.Task.DelayAfterConfirmationSeconds; delay > 0 {
		runAt := time.Now().UTC().Add(time.Duration(delay) * time.Second)
		p.Task.Schedule.RunAt, next = &runAt, &runAt
	}
	p.Task.NextRunAt = next
	t, err = s.store.SaveTask(ctx, p.Task)
	if err == nil {
		_ = s.cache.Del(ctx, proposalKey(company, member, id)).Err()
	}
	return t, err
}

func (s *DemoChat) TransitionTask(ctx context.Context, bearer, id, action string, version int64) (models.Task, error) {
	member, err := s.auth.sessionMember(ctx, bearer, action == "confirm" || action == "resume")
	if err != nil {
		return models.Task{}, err
	}
	if action == "confirm" {
		return s.ConfirmTask(ctx, member.Company.ID, member.ID, id, version)
	}
	t, err := s.store.Task(ctx, member.Company.ID, member.ID, id)
	if err != nil {
		return t, err
	}
	return s.transitionStoredTask(ctx, t, action, version)
}

func (s *DemoChat) transitionStoredTask(ctx context.Context, t models.Task, action string, version int64) (models.Task, error) {
	from := t.Status
	entitled := false
	switch action {
	case "confirm", "resume":
		if (action == "confirm" && from != "pending_confirmation") || (action == "resume" && from != "paused") {
			return t, repositories.ErrTaskState
		}
		next, err := scheduleNext(t.Schedule, time.Now())
		if err != nil {
			return t, err
		}
		t.Status, t.NextRunAt, entitled = "active", next, true
	case "pause":
		if from != "active" {
			return t, repositories.ErrTaskState
		}
		t.Status, t.NextRunAt = "paused", nil
	case "cancel":
		if from == "cancelled" {
			return t, repositories.ErrTaskState
		}
		t.Status, t.NextRunAt = "cancelled", nil
	default:
		return t, ErrTaskInput
	}
	return s.store.UpdateTask(ctx, t, version, from, entitled)
}

func (s *DemoChat) UpdateTask(ctx context.Context, bearer, id string, version int64, input models.TaskInput) (models.Task, error) {
	member, err := s.auth.sessionMember(ctx, bearer, true)
	if err != nil {
		return models.Task{}, err
	}
	t, err := s.store.Task(ctx, member.Company.ID, member.ID, id)
	if err != nil {
		return t, err
	}
	if input.AgentID != t.AgentID || input.InstructionRef != t.InstructionRef || t.Status == "cancelled" ||
		strings.TrimSpace(input.Title) == "" || len([]rune(input.Title)) > 200 {
		return t, ErrTaskInput
	}
	next, err := scheduleNext(input.Schedule, time.Now())
	if err != nil {
		return t, err
	}
	from := t.Status
	t.TaskInput, t.Status, t.NextRunAt = input, "pending_confirmation", next
	return s.store.UpdateTask(ctx, t, version, from, true)
}

func (s *DemoChat) RunTask(ctx context.Context, bearer, id, key string) (models.Execution, error) {
	member, err := s.auth.sessionMember(ctx, bearer, true)
	if err != nil {
		return models.Execution{}, err
	}
	return s.store.RunTaskNow(ctx, member.Company.ID, member.ID, id, key)
}

func (s *DemoChat) writeTaskInstructions(ctx context.Context, t models.Task, instructions string) (string, error) {
	g := s.engine.google
	if g == nil {
		return "", ErrTaskStorage
	}
	_, token, err := g.Tools(t.CompanyID, t.DriveID).access(ctx)
	if err != nil {
		return "", ErrTaskStorage
	}
	var created googleFile
	if err := g.googleJSON(ctx, http.MethodPost, googleDrive+"/files?fields=id", token,
		map[string]string{"name": "Flow private assignment instructions", "mimeType": googleDocument}, &created); err != nil {
		return "", ErrTaskStorage
	}
	if err := g.privateApprovalDoc(ctx, token, created.ID); err != nil {
		return "", ErrTaskStorage
	}
	revision, err := g.revision(ctx, token, created.ID)
	if err != nil {
		return "", ErrTaskStorage
	}
	encoded := base64.RawURLEncoding.EncodeToString([]byte(instructions))
	update := map[string]any{"writeControl": map[string]string{"requiredRevisionId": revision},
		"requests": []any{map[string]any{"insertText": map[string]any{"location": map[string]int{"index": 1}, "text": encoded}}}}
	if err := g.googleJSON(ctx, http.MethodPost, googleDocs+"/"+created.ID+":batchUpdate", token, update, nil); err != nil {
		return "", ErrTaskStorage
	}
	saved, err := g.reportBody(ctx, token, created.ID)
	if err != nil || saved != encoded+"\n" {
		return "", ErrTaskStorage
	}
	if err := g.privateApprovalDoc(ctx, token, created.ID); err != nil {
		return "", ErrTaskStorage
	}
	return created.ID, nil
}

func (s *DemoChat) taskInstructions(ctx context.Context, item repositories.ClaimedExecution) (string, error) {
	t, err := s.store.Task(ctx, item.CompanyID, item.MemberID, item.TaskID)
	if err != nil {
		return "", err
	}
	if t.Status != "active" {
		return "", repositories.ErrTaskState
	}
	if _, err := s.auth.activeMember(ctx, item.MemberID, true); err != nil {
		return "", err
	}
	g := s.engine.google
	if g == nil {
		return "", ErrTaskStorage
	}
	_, token, err := g.Tools(t.CompanyID, t.DriveID).access(ctx)
	if err != nil {
		return "", ErrTaskStorage
	}
	if err := g.privateApprovalDoc(ctx, token, t.FileID); err != nil {
		return "", ErrTaskStorage
	}
	content, err := g.reportBody(ctx, token, t.FileID)
	if err != nil {
		return "", ErrTaskStorage
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(content, "\n"))
	if err != nil {
		return "", ErrTaskStorage
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != t.Digest {
		return "", ErrTaskStorage
	}
	return string(raw), nil
}
