package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
	"google.golang.org/genai"
)

const demoChatTTL = 30 * time.Minute

var ErrChatInput = errors.New("enter a message of 1–20000 characters")
var ErrChatSession = errors.New("conversation expired or was cleared; start a new task or provide the missing context again")

type DemoChat struct {
	auth      *DemoAuth
	store     repositories.DemoExecutions
	cache     *redis.Client
	engine    chatEngine
	digestKey []byte
}

func NewDemoChat(auth *DemoAuth, store repositories.DemoExecutions, cache *redis.Client,
	agents repositories.DemoAgents, connections *DemoConnections, google *GoogleOAuth) *DemoChat {
	return &DemoChat{auth, store, cache, chatEngine{auth: auth, agents: agents, connections: connections, google: google}, auth.key}
}

func (s *DemoChat) Submit(ctx context.Context, bearer, agentID, key, text, sessionID string) (models.Execution, error) {
	member, err := s.auth.sessionMember(ctx, bearer, true)
	if err != nil {
		return models.Execution{}, err
	}
	item := repositories.ClaimedExecution{CompanyID: member.Company.ID, MemberID: member.ID, AgentID: agentID, SessionID: sessionID}
	if sessionID != "" {
		id, err := uuid.Parse(sessionID)
		if err != nil || id.String() != sessionID {
			return models.Execution{}, ErrChatSession
		}
		if _, err := s.readSession(ctx, item); err != nil {
			return models.Execution{}, err
		}
	}
	return s.submit(ctx, item, key, text)
}

func (s *DemoChat) submit(ctx context.Context, item repositories.ClaimedExecution, key, text string) (models.Execution, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 20000 || strings.ContainsRune(text, 0) {
		return models.Execution{}, ErrChatInput
	}
	item.ID = uuid.NewString()
	explicitSession := item.SessionID
	if item.SessionID == "" {
		item.SessionID = uuid.NewString()
	}
	digest := hmac.New(sha256.New, s.digestKey)
	digest.Write([]byte("flow:web-chat\x00" + item.CompanyID + ":" + item.MemberID + ":" + item.AgentID + "\x00"))
	digest.Write([]byte(text))
	if explicitSession != "" {
		digest.Write([]byte("\x00" + explicitSession))
	}
	return s.store.Submit(ctx, item, key, digest.Sum(nil), func() error {
		if explicitSession == "" || item.LineConnection != "" {
			if err := s.beginSession(ctx, item); err != nil {
				return err
			}
		}
		return s.cache.Set(ctx, chatCacheKey("input", item), text, demoChatTTL).Err()
	})
}

func (s *DemoChat) Get(ctx context.Context, bearer, executionID string) (models.Execution, string, error) {
	member, err := s.auth.sessionMember(ctx, bearer, false)
	if err != nil {
		return models.Execution{}, "", err
	}
	execution, err := s.store.Get(ctx, member.Company.ID, member.ID, executionID)
	if err != nil || execution.Status == "queued" || execution.Status == "cancelled" {
		return execution, "", err
	}
	item := repositories.ClaimedExecution{ID: executionID, CompanyID: member.Company.ID, MemberID: member.ID}
	if execution.Status == "waiting_for_information" {
		if proposal, err := s.taskProposal(ctx, item.CompanyID, item.MemberID, item.ID); err == nil {
			execution.ScheduleProposal = &proposal.Task
		}
	}
	kind := "reply"
	if execution.Status == "running" {
		kind = "partial"
	}
	text, err := s.cache.Get(ctx, chatCacheKey(kind, item)).Result()
	if errors.Is(err, redis.Nil) {
		err = nil
	}
	return execution, text, err
}

func (s *DemoChat) Cancel(ctx context.Context, bearer, id string) (models.Execution, error) {
	member, err := s.auth.sessionMember(ctx, bearer, false)
	if err != nil {
		return models.Execution{}, err
	}
	item, err := s.store.Cancel(ctx, member.Company.ID, member.ID, id)
	if err == nil && item.Status == "cancelled" {
		_ = s.cache.Del(ctx, chatCacheKey("input", repositories.ClaimedExecution{
			ID: id, CompanyID: member.Company.ID, MemberID: member.ID,
		})).Err()
	}
	return item, err
}

func (s *DemoChat) ScheduleWork(ctx context.Context) {
	started := time.Now().UTC()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now().UTC()
			if err := s.store.DueTask(ctx, now, started, func(t models.Task) *time.Time {
				if t.Schedule.Kind == "once" {
					return nil
				}
				next, _ := scheduleNext(t.Schedule, now)
				return next
			}); err != nil && ctx.Err() == nil {
				log.Print("scheduled assignment could not be queued")
			}
		}
	}
}

func (s *DemoChat) Work(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			item, err := s.store.Claim(ctx)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				if ctx.Err() == nil {
					log.Print("demo chat worker could not claim an execution")
				}
				continue
			}
			s.run(ctx, item)
		}
	}
}

func (s *DemoChat) FollowUp(ctx context.Context, bearer, id, key, text, sessionID string) (models.Execution, error) {
	member, err := s.auth.sessionMember(ctx, bearer, true)
	if err != nil {
		return models.Execution{}, err
	}
	previous, err := s.store.ExecutionRoute(ctx, member.Company.ID, member.ID, id)
	if err != nil {
		return models.Execution{}, err
	}
	if previous.SessionID == "" || (sessionID != "" && sessionID != previous.SessionID) {
		return models.Execution{}, ErrChatSession
	}
	return s.Submit(ctx, bearer, previous.AgentID, key, text, previous.SessionID)
}

func (s *DemoChat) ListExecutions(ctx context.Context, bearer string, limit, offset int) ([]models.Execution, int, error) {
	member, err := s.auth.sessionMember(ctx, bearer, false)
	if err != nil {
		return nil, 0, err
	}
	return s.store.List(ctx, member.Company.ID, member.ID, limit, offset)
}

type executionStageError struct {
	stage string
	cause error
}

func (e *executionStageError) Error() string { return e.stage }
func (e *executionStageError) Unwrap() error { return e.cause }

func atExecutionStage(stage string, err error) error {
	if err == nil {
		return nil
	}
	return &executionStageError{stage: stage, cause: err}
}

func modelHTTPStatus(err error) int {
	var value genai.APIError
	if errors.As(err, &value) {
		return value.Code
	}
	var pointer *genai.APIError
	if errors.As(err, &pointer) && pointer != nil {
		return pointer.Code
	}
	return 0
}

func executionFailureDetail(err error) (string, string) {
	stage := "execution"
	var staged *executionStageError
	if errors.As(err, &staged) {
		stage = staged.stage
	}
	for errors.Unwrap(err) != nil {
		err = errors.Unwrap(err)
	}
	return stage, fmt.Sprintf("%T", err)
}

func (s *DemoChat) run(ctx context.Context, item repositories.ClaimedExecution) {
	runCtx, cancel := context.WithTimeout(ctx, 100*time.Second)
	defer cancel()
	status, code := "failed", "EXECUTION_FAILED"
	var result chatResult
	var failure error
	defer func() {
		if status == "failed" || status == "needs_reconciliation" {
			stage, kind := executionFailureDetail(failure)
			log.Printf("execution failed execution_id=%s status=%s code=%s stage=%s error_type=%s model_http_status=%d", item.ID, status, code, stage, kind, modelHTTPStatus(failure))
		}
		finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		if result.reply != "" && (status == "completed" || status == "waiting_for_information" || status == "waiting_for_approval" || code == "GMAIL_APPROVAL_STORAGE_REQUIRED") {
			_ = s.cache.Set(finish, chatCacheKey("reply", item), result.reply, demoChatTTL).Err()
		}
		_ = s.cache.Del(finish, chatCacheKey("input", item)).Err()
		if err := s.store.Finish(finish, item.ID, status, result.link, code, result.writeAttempted); err != nil {
			log.Printf("execution result persistence failed execution_id=%s error_type=%T", item.ID, err)
		}
	}()
	approval, approvalErr := s.store.GmailApproval(runCtx, item.CompanyID, item.MemberID, item.ID)
	if approvalErr == nil {
		if approval.Status != "approved" {
			code = "GMAIL_APPROVAL_UNAVAILABLE"
			failure = atExecutionStage("approval_status", errors.New("approval is not approved"))
			return
		}
		go s.watchCancellation(runCtx, item.ID, cancel)
		apply := s.sendApprovedGmail
		stage, success, uncertain, unavailable := "gmail_send", "Email sent and verified in Gmail.", "GMAIL_SEND_UNCERTAIN", "GMAIL_APPROVAL_UNAVAILABLE"
		if approval.ActionType == models.ChangeOdooTask {
			apply = s.applyApprovedOdoo
			stage, success, uncertain, unavailable = "odoo_task_change", "Task saved and verified in Odoo.", "ODOO_WRITE_UNCERTAIN", "ODOO_TASK_UNAVAILABLE"
		} else if approval.ActionType == models.CreateCalendarEvent {
			apply = s.createApprovedCalendarEvent
			stage, success, uncertain, unavailable = "calendar_create", "Event created and verified in Google Calendar.", "CALENDAR_CREATE_UNCERTAIN", "CALENDAR_APPROVAL_UNAVAILABLE"
		} else if approval.ActionType == models.PrepareGoogleUpdate {
			apply = func(ctx context.Context, item repositories.ClaimedExecution, approval models.GmailApproval) (string, bool, error) {
				link, suggestion, attempted, err := s.applyApprovedDocument(ctx, item, approval)
				if suggestion != "" {
					success += "\n\n" + suggestion
				}
				return link, attempted, err
			}
			stage, success, uncertain, unavailable = "document_update", "Document updated and verified in Google Docs.", "DOCUMENT_UPDATE_UNCERTAIN", "DOCUMENT_UPDATE_UNAVAILABLE"
		}
		link, attempted, err := apply(runCtx, item, approval)
		failure = atExecutionStage(stage, err)
		result.link, result.writeAttempted = link, attempted
		switch {
		case err == nil:
			status, code, result.reply = "completed", "", success
			s.rememberApprovalReply(runCtx, item, result.reply)
		case attempted:
			status, code = "needs_reconciliation", uncertain
		case errors.Is(err, errOdooTaskChanged):
			code = "ODOO_TASK_CHANGED"
		case approval.ActionType == models.PrepareGoogleUpdate && errors.Is(err, ErrGoogleEdit):
			code = "DOCUMENT_REVISION_CHANGED"
		default:
			code = unavailable
		}
		return
	}
	if !errors.Is(approvalErr, repositories.ErrApprovalUnavailable) {
		failure = atExecutionStage("approval_lookup", approvalErr)
		return
	}
	var transcript models.ChatSession
	var text string
	var err error
	if item.TaskID != "" {
		if item.ScheduledFor != nil && time.Since(*item.ScheduledFor) > time.Minute {
			status, code = "cancelled", "SCHEDULE_OCCURRENCE_MISSED"
			return
		}
		text, err = s.taskInstructions(runCtx, item)
		if err != nil {
			failure = atExecutionStage("task_instructions", err)
			code = "TASK_INSTRUCTIONS_UNAVAILABLE"
			return
		}
	} else {
		text, err = s.cache.Get(runCtx, chatCacheKey("input", item)).Result()
		failure = atExecutionStage("input_lookup", err)
		if err == nil && item.SessionID != "" {
			transcript, err = s.readSession(runCtx, item)
			failure = atExecutionStage("history_lookup", err)
			if errors.Is(err, ErrChatSession) {
				status, code, result.reply = "waiting_for_information", "SESSION_EXPIRED", ErrChatSession.Error()
				return
			}
		}
	}
	if errors.Is(err, redis.Nil) {
		status, code = "waiting_for_information", "MESSAGE_EXPIRED"
		result.reply = "The queued message expired. Send it again to start a new run."
		return
	}
	if err != nil {
		return
	}
	go s.watchCancellation(runCtx, item.ID, cancel)
	partialKey := chatCacheKey("partial", item)
	result, err = s.engine.Run(runCtx, item, text, transcript.Messages, func(partial string) {
		if partial == "" {
			_ = s.cache.Del(runCtx, partialKey).Err()
			return
		}
		_ = s.cache.Set(runCtx, partialKey, partial, 2*time.Minute).Err()
	})
	_ = s.cache.Del(runCtx, partialKey).Err()
	failure = err
	if result.scheduleProposal != nil && runCtx.Err() == nil {
		task, proposalErr := s.saveTaskProposal(runCtx, item, *result.scheduleProposal)
		if proposalErr != nil {
			status, code, result.reply = "waiting_for_information", "SCHEDULE_PROPOSAL_UNAVAILABLE", proposalErr.Error()
			return
		}
		loc, _ := time.LoadLocation(task.Schedule.Timezone)
		nextRun := task.NextRunAt.In(loc).Format(time.RFC3339)
		if task.DelayAfterConfirmationSeconds > 0 {
			nextRun = fmt.Sprintf("%d seconds after confirmation (runs once)", task.DelayAfterConfirmationSeconds)
		}
		result.reply = fmt.Sprintf("%s\nTimezone: %s\nNext run: %s\nAssignment: %s\nConfirm this assignment before it runs.", task.Title, task.Schedule.Timezone, nextRun, result.scheduleProposal.Instructions)
		status, code = "waiting_for_information", ""
		s.remember(runCtx, item, transcript, text, result.reply)
		return
	}
	if err == nil {
		s.remember(runCtx, item, transcript, text, result.reply)
	}
	if proposal := result.odooProposal; proposal != nil && runCtx.Err() == nil {
		approval := models.GmailApproval{ActionType: models.ChangeOdooTask, DriveID: proposal.DriveID, AgentVersion: proposal.AgentVersion}
		if err := s.storeApprovalProposal(runCtx, item, approval, proposal.Change); err != nil {
			failure = atExecutionStage("approval_storage", err)
			status, code = "failed", "ODOO_APPROVAL_STORAGE_REQUIRED"
			return
		}
		status, code, result.reply = "waiting_for_approval", "", "Review the proposed Odoo task change before approving."
		return
	}
	if proposal := result.calendarProposal; proposal != nil && runCtx.Err() == nil {
		approval := models.GmailApproval{ActionType: models.CreateCalendarEvent, DriveID: proposal.DriveID, AgentVersion: proposal.AgentVersion}
		if err := s.storeApprovalProposal(runCtx, item, approval, proposal.Event); err != nil {
			failure = atExecutionStage("approval_storage", err)
			status, code = "failed", "CALENDAR_APPROVAL_STORAGE_REQUIRED"
			return
		}
		status, code, result.reply = "waiting_for_approval", "", "Review and approve the Google Calendar event."
		return
	}
	if proposal := result.documentProposal; proposal != nil && runCtx.Err() == nil {
		approval := models.GmailApproval{ActionType: models.PrepareGoogleUpdate, DriveID: proposal.DriveID, AgentVersion: proposal.AgentVersion}
		if err := s.storeApprovalProposal(runCtx, item, approval, proposal.Edit); err != nil {
			failure = atExecutionStage("approval_storage", err)
			status, code = "failed", "DOCUMENT_APPROVAL_STORAGE_REQUIRED"
			return
		}
		status, code, result.reply = "waiting_for_approval", "", "Review and approve the exact change before Flow edits the original Google Doc."
		return
	}
	if result.gmailProposal != nil && runCtx.Err() == nil {
		if err := s.storeGmailProposal(runCtx, item, *result.gmailProposal); err != nil {
			failure = atExecutionStage("approval_storage", err)
			result.reply = "Flow could not save the approval in private Google Drive storage. No email was sent."
			status, code = "failed", "GMAIL_APPROVAL_STORAGE_REQUIRED"
			return
		}
		status, code, result.reply = "waiting_for_approval", "", "Review and approve the email before it is sent."
		return
	}
	switch {
	case err == nil:
		status, code = "completed", ""
	case result.link != "":
		status, code = "completed", ""
		result.reply = ""
	case result.writeAttempted:
		status, code = "needs_reconciliation", "REPORT_WRITE_UNCERTAIN"
	case errors.Is(err, context.Canceled):
		status, code = "cancelled", ""
	case errors.Is(err, context.DeadlineExceeded):
		code = "EXECUTION_TIMED_OUT"
	case errors.Is(err, ErrDemoForbidden), errors.Is(err, ErrDemoUnauthorized), errors.Is(err, repositories.ErrExecutionAgentInactive):
		code = "EXECUTION_ACCESS_CHANGED"
	default:
		switch modelHTTPStatus(err) {
		case 401, 403:
			code = "MODEL_ACCESS_DENIED"
		case 404:
			code = "MODEL_UNAVAILABLE"
		case 429:
			code = "MODEL_RATE_LIMITED"
		}
	}
}

func (s *DemoChat) watchCancellation(ctx context.Context, id string, cancel context.CancelFunc) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			stopped, err := s.store.CancelRequested(ctx, id)
			if err == nil && stopped {
				cancel()
				return
			}
		}
	}
}

func chatCacheKey(kind string, item repositories.ClaimedExecution) string {
	return "demo:chat:" + kind + ":" + item.CompanyID + ":" + item.MemberID + ":" + item.ID
}
