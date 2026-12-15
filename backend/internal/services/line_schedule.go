package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"flow-ai-workforce/backend/internal/repositories"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

func lineScheduleDecision(key []byte, item repositories.ClaimedExecution) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(strings.Join([]string{"line-schedule-v1", item.ID, item.CompanyID, item.MemberID, item.AgentID, item.LineConnection, item.LineUser}, "\x00")))
	return "schedule:" + item.ID + ":" + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s Line) lineScheduleCard(item repositories.ClaimedExecution, proposal savedTaskProposal) []any {
	task := proposal.Task
	location, err := time.LoadLocation(task.Schedule.Timezone)
	if err != nil {
		location = time.UTC
	}
	when := "Next run: " + task.NextRunAt.In(location).Format("2 Jan 2006 at 15:04:05 MST")
	if task.DelayAfterConfirmationSeconds > 0 {
		when = "Runs once, " + scheduleDelayText(task.DelayAfterConfirmationSeconds) + " after you confirm."
	}
	lines := []string{task.Title, "Timezone: " + task.Schedule.Timezone, when}
	if task.Schedule.Cron != "" {
		lines = append(lines, "Recurring schedule: "+task.Schedule.Cron)
	}
	lines = append(lines, proposal.Instructions)
	return lineReviewCard("Confirm schedule", lines, nil, linePostbackButton("Confirm schedule", lineScheduleDecision(s.Chat.digestKey, item), "#765500"))
}

func (s Line) acceptSchedulePostback(ctx context.Context, company, connection, token string, event lineEvent) error {
	parts := strings.Split(event.Postback.Data, ":")
	if len(parts) != 3 {
		return nil
	}
	id, err := uuid.Parse(parts[1])
	if err != nil || id.String() != parts[1] {
		return nil
	}
	member, worker, err := s.Store.Binding(ctx, connection, event.Source.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	item := repositories.ClaimedExecution{ID: id.String(), CompanyID: company, MemberID: member, AgentID: worker, LineConnection: connection, LineUser: event.Source.UserID}
	if !hmac.Equal([]byte(event.Postback.Data), []byte(lineScheduleDecision(s.Chat.digestKey, item))) {
		return nil
	}
	return s.queueLineScheduleConfirmation(ctx, item)
}

const lineScheduleQueue = "flow:line:schedule-confirm"

func (s Line) queueLineScheduleConfirmation(ctx context.Context, item repositories.ClaimedExecution) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	_, err = s.Chat.cache.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.ZAddNX(ctx, lineScheduleQueue, redis.Z{Score: float64(time.Now().Unix()), Member: string(raw)})
		pipe.Expire(ctx, lineScheduleQueue, taskProposalTTL)
		return nil
	})
	return err
}

var claimLineSchedule = redis.NewScript(`
local job = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'LIMIT', 0, 1)[1]
if not job then return nil end
redis.call('ZADD', KEYS[1], ARGV[2], job)
return job
`)

func (s Line) workLineScheduleConfirmations(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			step, cancel := context.WithTimeout(ctx, 45*time.Second)
			s.processLineScheduleConfirmation(step)
			cancel()
		}
	}
}

func (s Line) processLineScheduleConfirmation(ctx context.Context) {
	now := time.Now()
	raw, err := claimLineSchedule.Run(ctx, s.Chat.cache, []string{lineScheduleQueue}, now.Unix(), now.Add(time.Minute).Unix()).Text()
	if err != nil {
		return
	}
	var item repositories.ClaimedExecution
	if json.Unmarshal([]byte(raw), &item) != nil {
		_ = s.Chat.cache.ZRem(ctx, lineScheduleQueue, raw).Err()
		return
	}
	company, credentials, err := s.credentials(ctx, item.LineConnection, true)
	if errors.Is(err, repositories.ErrConnectionNotFound) || (err == nil && company != item.CompanyID) {
		_ = s.Chat.cache.ZRem(ctx, lineScheduleQueue, raw).Err()
		return
	}
	if err != nil {
		return
	}
	member, worker, err := s.Store.Binding(ctx, item.LineConnection, item.LineUser)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (member != item.MemberID || worker != item.AgentID)) {
		_ = s.Chat.cache.ZRem(ctx, lineScheduleQueue, raw).Err()
		return
	}
	if err != nil {
		return
	}
	owner, err := s.Auth.activeMember(ctx, member, true)
	if errors.Is(err, ErrDemoForbidden) || errors.Is(err, ErrDemoUnauthorized) || (err == nil && owner.Company.ID != company) {
		_ = s.Chat.cache.ZRem(ctx, lineScheduleQueue, raw).Err()
		return
	}
	if err != nil {
		return
	}
	message := s.confirmLineSchedule(ctx, item)
	payload, _ := json.Marshal(map[string]any{"to": item.LineUser, "messages": []any{map[string]string{"type": "text", "text": message}}})
	retry := uuid.NewSHA1(uuid.NameSpaceOID, []byte("flow:line:schedule-confirm:"+item.LineConnection+":"+item.ID)).String()
	status, err := lineRequest(ctx, http.MethodPost, "/v2/bot/message/push", credentials.Token, retry, payload, nil)
	if err != nil || status == http.StatusTooManyRequests || status >= 500 {
		return
	}
	if status != http.StatusOK && status != http.StatusConflict {
		log.Printf("schedule confirmation delivery failed task_id=%s line_http_status=%d", item.ID, status)
	}
	_ = s.Chat.cache.ZRem(ctx, lineScheduleQueue, raw).Err()
}

func (s Line) confirmLineSchedule(ctx context.Context, item repositories.ClaimedExecution) string {
	task, err := s.Chat.taskForMember(ctx, item.CompanyID, item.MemberID, item.ID)
	if err != nil || task.AgentID != item.AgentID || task.LineConnection != item.LineConnection || task.LineUser != item.LineUser {
		return "This schedule proposal is no longer available. Ask for a new proposal."
	}
	if task.Status == "pending_confirmation" {
		task, err = s.Chat.ConfirmTask(ctx, item.CompanyID, item.MemberID, item.ID, task.Version)
		switch {
		case errors.Is(err, ErrTaskInput):
			return "That run time has passed. Ask for a new schedule."
		case errors.Is(err, ErrTaskStorage):
			return "Flow could not save the assignment in private Google Drive storage. The schedule did not start."
		case errors.Is(err, repositories.ErrTaskState):
			return "This schedule is already being confirmed or has been handled."
		case err != nil:
			log.Printf("line schedule confirmation failed task_id=%s error_type=%T", item.ID, err)
			return "Flow could not confirm this schedule. Ask for a new proposal."
		}
	}
	if task.Status != "active" || task.NextRunAt == nil {
		return "This schedule has already been handled."
	}
	location, err := time.LoadLocation(task.Schedule.Timezone)
	if err != nil {
		location = time.UTC
	}
	next := task.NextRunAt.In(location).Format("2 Jan 2006 at 15:04:05 MST")
	return "Confirmed. Next run: " + next + ". I will send the result here when it is ready."
}

func scheduleDelayText(seconds int) string {
	amount, unit := seconds, "second"
	if seconds%3600 == 0 {
		amount, unit = seconds/3600, "hour"
	} else if seconds%60 == 0 {
		amount, unit = seconds/60, "minute"
	}
	if amount != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", amount, unit)
}
