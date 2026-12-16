package repositories

import (
	"context"
	"crypto/hmac"
	_ "embed"
	"errors"
	"time"

	"flow-ai-workforce/backend/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed 005_demo_executions.sql
var executionSchema string

var (
	ErrExecutionMissing       = errors.New("execution not found")
	ErrExecutionConflict      = errors.New("idempotency key already used with different input")
	ErrExecutionQueueFull     = errors.New("the demo queue is full")
	ErrExecutionAgentInactive = errors.New("activate the selected agent before sending a message")
)

type DemoExecutions struct{ DB *pgxpool.Pool }

type ClaimedExecution struct {
	ID, CompanyID, MemberID, AgentID string
	LineConnection, LineUser         string
	SessionID, TaskID                string
	ScheduledFor                     *time.Time
}

const executionColumns = "id, agent_id, status, created_at, result_ref, error_code, session_id, task_id, CASE WHEN task_id IS NOT NULL THEN 'routine' WHEN line_connection_id IS NOT NULL THEN 'line' ELSE 'web' END"

func (r DemoExecutions) Migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(38031805)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, executionSchema); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, taskSchema)
		return err
	})
}

func scanExecution(row pgx.Row) (models.Execution, error) {
	var item models.Execution
	err := row.Scan(&item.ID, &item.AgentID, &item.Status, &item.CreatedAt, &item.ResultRef, &item.ErrorCode, &item.SessionID, &item.TaskID, &item.Channel)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrExecutionMissing
	}
	return item, err
}

func (r DemoExecutions) Submit(ctx context.Context, item ClaimedExecution, key string, digest []byte, cacheInput func() error) (models.Execution, error) {
	var result models.Execution
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, item.CompanyID, true); err != nil {
			return err
		}
		if item.LineConnection != "" {
			existing, err := scanExecution(tx.QueryRow(ctx, "SELECT "+executionColumns+" FROM demo_executions WHERE line_connection_id=$1 AND request_key=$2", item.LineConnection, key))
			if err == nil {
				result = existing
				return nil
			}
			if !errors.Is(err, ErrExecutionMissing) {
				return err
			}
			var bound bool
			err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM demo_line_bindings b JOIN demo_connections c ON c.id=b.connection_id
WHERE c.id=$1 AND c.company_id=$2 AND c.status='connected' AND b.member_id=$3 AND b.agent_id=$4 AND b.line_user=$5)`,
				item.LineConnection, item.CompanyID, item.MemberID, item.AgentID, item.LineUser).Scan(&bound)
			if err != nil {
				return err
			}
			if !bound {
				return ErrConnectionNotFound
			}
		}
		var previous string
		var saved []byte
		err := tx.QueryRow(ctx, `SELECT id, request_digest FROM demo_executions
WHERE company_id=$1 AND member_id=$2 AND agent_id=$3 AND request_key=$4`,
			item.CompanyID, item.MemberID, item.AgentID, key).Scan(&previous, &saved)
		if err == nil {
			if !hmac.Equal(saved, digest) {
				return ErrExecutionConflict
			}
			result, err = scanExecution(tx.QueryRow(ctx, "SELECT "+executionColumns+" FROM demo_executions WHERE id=$1", previous))
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var active bool
		err = tx.QueryRow(ctx, "SELECT active FROM demo_agents WHERE company_id=$1 AND id=$2", item.CompanyID, item.AgentID).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAgentNotFound
		}
		if err != nil {
			return err
		}
		if !active {
			return ErrExecutionAgentInactive
		}
		var outstanding int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM demo_executions WHERE company_id=$1 AND status IN ('queued','running')",
			item.CompanyID).Scan(&outstanding); err != nil {
			return err
		}
		if outstanding >= 10 {
			return ErrExecutionQueueFull
		}
		if item.SessionID != "" {
			var busy bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM demo_executions WHERE company_id=$1 AND member_id=$2 AND agent_id=$3 AND session_id=$4 AND status IN ('queued','running'))", item.CompanyID, item.MemberID, item.AgentID, item.SessionID).Scan(&busy); err != nil {
				return err
			}
			if busy {
				return ErrExecutionQueueFull
			}
		}
		if err := cacheInput(); err != nil {
			return err
		}
		result, err = scanExecution(tx.QueryRow(ctx, `INSERT INTO demo_executions (id,company_id,member_id,agent_id,request_key,request_digest,line_connection_id,line_user,session_id)
VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,'')::uuid,NULLIF($8,''),NULLIF($9,'')::uuid) RETURNING `+executionColumns, item.ID, item.CompanyID, item.MemberID, item.AgentID, key, digest, item.LineConnection, item.LineUser, item.SessionID))
		return err
	})
	return result, err
}

func (r DemoExecutions) Get(ctx context.Context, company, member, id string) (models.Execution, error) {
	return scanExecution(r.DB.QueryRow(ctx, "SELECT "+executionColumns+" FROM demo_executions WHERE company_id=$1 AND member_id=$2 AND id=$3", company, member, id))
}

func (r DemoExecutions) List(ctx context.Context, company, member string, limit, offset int) ([]models.Execution, int, error) {
	var total int
	if err := r.DB.QueryRow(ctx, "SELECT count(*) FROM demo_executions WHERE company_id=$1 AND member_id=$2", company, member).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.DB.Query(ctx, "SELECT "+executionColumns+" FROM demo_executions WHERE company_id=$1 AND member_id=$2 ORDER BY created_at DESC,id LIMIT $3 OFFSET $4", company, member, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	result := []models.Execution{}
	for rows.Next() {
		execution, err := scanExecution(rows)
		if err != nil {
			return nil, 0, err
		}
		result = append(result, execution)
	}
	return result, total, rows.Err()
}

func (r DemoExecutions) Cancel(ctx context.Context, company, member, id string) (models.Execution, error) {
	return scanExecution(r.DB.QueryRow(ctx, `UPDATE demo_executions SET
status=CASE WHEN status IN ('queued','waiting_for_information','waiting_for_approval') THEN 'cancelled' ELSE status END,
cancel_requested=cancel_requested OR status='running'
WHERE company_id=$1 AND member_id=$2 AND id=$3 RETURNING `+executionColumns, company, member, id))
}

func (r DemoExecutions) Claim(ctx context.Context) (ClaimedExecution, error) {
	// A stale worker may have called Google. Never re-run an expired claim automatically.
	if _, err := r.DB.Exec(ctx, `UPDATE demo_executions SET status='needs_reconciliation', error_code='WORKER_INTERRUPTED'
WHERE status='running' AND lease_until < now()`); err != nil {
		return ClaimedExecution{}, err
	}
	var row ClaimedExecution
	err := r.DB.QueryRow(ctx, `WITH next AS (
SELECT id FROM demo_executions WHERE status='queued' ORDER BY created_at,id LIMIT 1 FOR UPDATE SKIP LOCKED
) UPDATE demo_executions e SET status='running', lease_until=now()+interval '3 minutes'
FROM next WHERE e.id=next.id RETURNING e.id,e.company_id,e.member_id,e.agent_id,coalesce(e.line_connection_id::text,''),coalesce(e.line_user,''),coalesce(e.session_id::text,''),coalesce(e.task_id::text,''),e.scheduled_for`).
		Scan(&row.ID, &row.CompanyID, &row.MemberID, &row.AgentID, &row.LineConnection, &row.LineUser, &row.SessionID, &row.TaskID, &row.ScheduledFor)
	return row, err
}

func (r DemoExecutions) CancelRequested(ctx context.Context, id string) (bool, error) {
	var cancelled bool
	err := r.DB.QueryRow(ctx, "SELECT cancel_requested OR status<>'running' FROM demo_executions WHERE id=$1", id).Scan(&cancelled)
	return cancelled, err
}

func (r DemoExecutions) Finish(ctx context.Context, id, status, link, code string, writeAttempted bool) error {
	_, err := r.DB.Exec(ctx, `UPDATE demo_executions SET
status=CASE WHEN cancel_requested THEN CASE WHEN $5::boolean THEN 'needs_reconciliation' ELSE 'cancelled' END ELSE $2 END,
result_ref=NULLIF($3,''), error_code=NULLIF($4,''), lease_until=NULL
WHERE id=$1 AND status='running'`, id, status, link, code, writeAttempted)
	return err
}
