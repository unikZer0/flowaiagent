package repositories

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"flow-ai-workforce/backend/internal/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

//go:embed 007_demo_tasks.sql
var taskSchema string
var ErrTaskMissing = errors.New("assignment not found")
var ErrTaskState = errors.New("assignment version or status changed")

const taskColumns = "id,company_id,member_id,agent_id,title,drive_id,file_id,digest,schedule,status,next_run_at,version,coalesce(line_connection_id::text,''),coalesce(line_user,'')"

func (r DemoExecutions) WorkerSchedules(ctx context.Context, company, member, agent string) ([]models.Task, error) {
	rows, err := r.DB.Query(ctx, "SELECT "+taskColumns+" FROM demo_tasks WHERE company_id=$1 AND member_id=$2 AND agent_id=$3 AND status IN ('active','paused','pending_confirmation') ORDER BY (status='active') DESC,next_run_at NULLS LAST,id LIMIT 20", company, member, agent)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Task, error) { return scanTask(row) })
}

func scanTask(row pgx.Row, extra ...any) (models.Task, error) {
	var t models.Task
	var schedule []byte
	fields := []any{&t.ID, &t.CompanyID, &t.MemberID, &t.AgentID, &t.Title, &t.DriveID, &t.FileID, &t.Digest, &schedule, &t.Status, &t.NextRunAt, &t.Version, &t.LineConnection, &t.LineUser}
	err := row.Scan(append(fields, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrTaskMissing
	}
	if err != nil {
		return t, err
	}
	t.InstructionRef = t.ID
	return t, json.Unmarshal(schedule, &t.Schedule)
}

func (r DemoExecutions) Task(ctx context.Context, company, member, id string) (models.Task, error) {
	return scanTask(r.DB.QueryRow(ctx, "SELECT "+taskColumns+" FROM demo_tasks WHERE company_id=$1 AND member_id=$2 AND id=$3", company, member, id))
}

func (r DemoExecutions) Tasks(ctx context.Context, company, member string, limit, offset int) ([]models.Task, int, error) {
	var total int
	if err := r.DB.QueryRow(ctx, "SELECT count(*) FROM demo_tasks WHERE company_id=$1 AND member_id=$2", company, member).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.DB.Query(ctx, "SELECT "+taskColumns+`,
        (SELECT jsonb_build_object('execution_id', e.id, 'at', coalesce(e.scheduled_for,e.created_at), 'status', e.status)
         FROM demo_executions e WHERE e.task_id=t.id AND e.company_id=t.company_id AND e.member_id=t.member_id
         ORDER BY e.created_at DESC,e.id DESC LIMIT 1)
        FROM demo_tasks t WHERE company_id=$1 AND member_id=$2
        ORDER BY next_run_at NULLS LAST,id LIMIT $3 OFFSET $4`, company, member, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	tasks := []models.Task{}
	for rows.Next() {
		var lastRun *models.TaskRun
		item, err := scanTask(rows, &lastRun)
		if err != nil {
			return nil, 0, err
		}
		item.LastRun = lastRun
		tasks = append(tasks, item)
	}
	return tasks, total, rows.Err()
}

func (r DemoExecutions) SaveTask(ctx context.Context, t models.Task) (models.Task, error) {
	var saved models.Task
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, t.CompanyID, true); err != nil {
			return err
		}
		data, err := json.Marshal(t.Schedule)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO demo_tasks
(id,company_id,member_id,agent_id,title,drive_id,file_id,digest,schedule,status,next_run_at,line_connection_id,line_user,version)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'active',$10,NULLIF($11,'')::uuid,NULLIF($12,''),2) ON CONFLICT(id) DO NOTHING`,
			t.ID, t.CompanyID, t.MemberID, t.AgentID, t.Title, t.DriveID, t.FileID, t.Digest, data, t.NextRunAt, t.LineConnection, t.LineUser); err != nil {
			return err
		}
		saved, err = scanTask(tx.QueryRow(ctx, "SELECT "+taskColumns+" FROM demo_tasks WHERE id=$1 AND company_id=$2 AND member_id=$3", t.ID, t.CompanyID, t.MemberID))
		if err == nil {
			_, err = tx.Exec(ctx, "UPDATE demo_executions SET status='completed' WHERE id=$1 AND company_id=$2 AND member_id=$3 AND status='waiting_for_information'", t.ID, t.CompanyID, t.MemberID)
		}
		return err
	})
	return saved, err
}

func (r DemoExecutions) UpdateTask(ctx context.Context, t models.Task, version int64, from string, entitled bool) (models.Task, error) {
	var updated models.Task
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, t.CompanyID, entitled); err != nil {
			return err
		}
		raw, err := json.Marshal(t.Schedule)
		if err != nil {
			return err
		}
		updated, err = scanTask(tx.QueryRow(ctx, `UPDATE demo_tasks SET title=$5,schedule=$6,status=$7,next_run_at=$8,version=version+1
WHERE id=$1 AND company_id=$2 AND member_id=$3 AND version=$4 AND status=$9 RETURNING `+taskColumns,
			t.ID, t.CompanyID, t.MemberID, version, t.Title, raw, t.Status, t.NextRunAt, from))
		if errors.Is(err, ErrTaskMissing) {
			return ErrTaskState
		}
		if err != nil {
			return err
		}
		if t.Status != "active" {
			_, err = tx.Exec(ctx, "UPDATE demo_executions SET status='cancelled' WHERE task_id=$1 AND status IN ('queued','waiting_for_approval')", t.ID)
		}
		return err
	})
	return updated, err
}

func (r DemoExecutions) DueTask(ctx context.Context, now, started time.Time, next func(models.Task) *time.Time) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		t, err := scanTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM demo_tasks t
WHERE t.status='active' AND t.next_run_at<=$1
ORDER BY t.next_run_at,t.id LIMIT 1 FOR UPDATE SKIP LOCKED`, now))
		if errors.Is(err, ErrTaskMissing) {
			return nil
		}
		if err != nil {
			return err
		}
		following := next(t)
		if _, err := tx.Exec(ctx, "UPDATE demo_tasks SET next_run_at=$2 WHERE id=$1", t.ID, following); err != nil {
			return err
		}
		if t.NextRunAt.Before(started) || now.Sub(*t.NextRunAt) > time.Minute {
			return nil
		}
		_, err = queueTask(ctx, tx, t, "due:"+t.ID+":"+t.NextRunAt.UTC().Format(time.RFC3339Nano), t.NextRunAt)
		if errors.Is(err, ErrTaskState) {
			return nil
		}
		return err
	})
}

func (r DemoExecutions) RunTaskNow(ctx context.Context, company, member, id, key string) (models.Execution, error) {
	var execution models.Execution
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, true); err != nil {
			return err
		}
		task, err := scanTask(tx.QueryRow(ctx, "SELECT "+taskColumns+" FROM demo_tasks WHERE id=$1 AND company_id=$2 AND member_id=$3 FOR UPDATE", id, company, member))
		if err != nil {
			return err
		}
		execution, err = queueTask(ctx, tx, task, "manual:"+id+":"+key, nil)
		return err
	})
	return execution, err
}

func queueTask(ctx context.Context, tx pgx.Tx, t models.Task, key string, due *time.Time) (models.Execution, error) {
	existing, err := scanExecution(tx.QueryRow(ctx, "SELECT "+executionColumns+" FROM demo_executions WHERE task_id=$1 AND request_key=$2", t.ID, key))
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, ErrExecutionMissing) {
		return existing, err
	}
	if t.Status != "active" {
		return existing, ErrTaskState
	}
	result, err := scanExecution(tx.QueryRow(ctx, `INSERT INTO demo_executions
(id,company_id,member_id,agent_id,request_key,request_digest,line_connection_id,line_user,task_id,scheduled_for)
SELECT $1,t.company_id,t.member_id,t.agent_id,$2,''::bytea,t.line_connection_id,t.line_user,t.id,$4
FROM demo_tasks t JOIN demo_companies c ON c.id=t.company_id
JOIN demo_members m ON m.id=t.member_id AND m.company_id=c.id
JOIN demo_agents a ON a.id=t.agent_id AND a.company_id=c.id
WHERE t.id=$3 AND c.entitled AND m.active AND a.active
AND NOT EXISTS (SELECT 1 FROM demo_executions WHERE task_id=t.id AND status IN ('queued','running','waiting_for_approval','needs_reconciliation'))
RETURNING `+executionColumns, uuid.NewString(), key, t.ID, due))
	if errors.Is(err, ErrExecutionMissing) {
		return result, ErrTaskState
	}
	return result, err
}

func (r DemoExecutions) ExecutionRoute(ctx context.Context, company, member, id string) (ClaimedExecution, error) {
	var row ClaimedExecution
	err := r.DB.QueryRow(ctx, `SELECT id,company_id,member_id,agent_id,coalesce(session_id::text,'') FROM demo_executions
WHERE company_id=$1 AND member_id=$2 AND id=$3`, company, member, id).Scan(&row.ID, &row.CompanyID, &row.MemberID, &row.AgentID, &row.SessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrExecutionMissing
	}
	return row, err
}
