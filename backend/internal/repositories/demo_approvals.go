package repositories

import (
	"context"
	"errors"

	"flow-ai-workforce/backend/internal/models"

	"github.com/jackc/pgx/v5"
)

var ErrApprovalUnavailable = errors.New("approval expired, was already decided, or is unavailable")

const gmailApprovalSelect = `SELECT p.execution_id,e.company_id,e.member_id,e.agent_id,
p.drive_id,coalesce(p.gmail_id::text,''),p.action_type,p.agent_version,p.proposal_ref,p.digest,
CASE WHEN p.status IN ('pending','approved') AND p.expires_at<=now() THEN 'expired' ELSE p.status END,p.expires_at
FROM demo_gmail_approvals p JOIN demo_executions e ON e.id=p.execution_id`

func scanGmailApproval(row pgx.Row) (models.GmailApproval, error) {
	item := models.GmailApproval{Version: 1}
	err := row.Scan(&item.ID, &item.CompanyID, &item.MemberID, &item.AgentID, &item.DriveID, &item.GmailID, &item.ActionType,
		&item.AgentVersion, &item.ProposalRef, &item.Digest, &item.Status, &item.ExpiresAt)
	item.ExecutionID = item.ID
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrApprovalUnavailable
	}
	return item, err
}

func (r DemoExecutions) PrepareGmailApproval(ctx context.Context, item models.GmailApproval) error {
	tag, err := r.DB.Exec(ctx, `INSERT INTO demo_gmail_approvals
        (execution_id,drive_id,gmail_id,agent_version,proposal_ref,digest,expires_at,action_type)
        SELECT id,$2,NULLIF($3,'')::uuid,$4,$5,$6, now()+interval '72 hours',$7
        FROM demo_executions WHERE id=$1 AND status='running' AND NOT cancel_requested`,
		item.ID, item.DriveID, item.GmailID, item.AgentVersion, item.ProposalRef, item.Digest, item.ActionType)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrApprovalUnavailable
	}
	return err
}

func (r DemoExecutions) GmailApproval(ctx context.Context, company, member, id string) (models.GmailApproval, error) {
	return scanGmailApproval(r.DB.QueryRow(ctx, gmailApprovalSelect+
		" WHERE e.company_id=$1 AND e.member_id=$2 AND p.execution_id=$3", company, member, id))
}

func (r DemoExecutions) DecideGmailApproval(ctx context.Context, approval models.GmailApproval, decision string) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, approval.CompanyID, true); err != nil {
			return err
		}
		status := "cancelled"
		if decision == "approve" {
			status = "queued"
		}
		tag, err := tx.Exec(ctx, `UPDATE demo_executions SET status=$4,
            line_delivered=CASE WHEN $4='queued' THEN false ELSE line_delivered END,
            line_delivery_at=CASE WHEN $4='queued' THEN NULL ELSE line_delivery_at END,
            line_delivery_error=CASE WHEN $4='queued' THEN NULL ELSE line_delivery_error END
            WHERE id=$1 AND company_id=$2 AND member_id=$3 AND status='waiting_for_approval'`,
			approval.ID, approval.CompanyID, approval.MemberID, status)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrApprovalUnavailable
		}
		tag, err = tx.Exec(ctx, `UPDATE demo_gmail_approvals SET status=CASE WHEN $3='approve' THEN 'approved' ELSE 'rejected' END,decided_at=now()
            WHERE execution_id=$1 AND status='pending' AND digest=$2 AND expires_at>now()`, approval.ID, approval.Digest, decision)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrApprovalUnavailable
		}
		return err
	})
}

func (r DemoExecutions) ConsumeGmailApproval(ctx context.Context, approval models.GmailApproval) error {
	tag, err := r.DB.Exec(ctx, `UPDATE demo_gmail_approvals p SET status='consumed'
        FROM demo_executions e WHERE p.execution_id=$1 AND p.digest=$2 AND p.status='approved' AND p.expires_at>now()
        AND e.id=p.execution_id AND e.status='running' AND NOT e.cancel_requested
        AND (e.task_id IS NULL OR EXISTS (SELECT 1 FROM demo_tasks t WHERE t.id=e.task_id AND t.status='active'))
        AND EXISTS (SELECT 1 FROM demo_agents a JOIN demo_companies c ON c.id=a.company_id
          JOIN demo_members m ON m.id=e.member_id AND m.company_id=c.id
          LEFT JOIN demo_connections g ON g.id=p.gmail_id AND g.company_id=c.id
          JOIN demo_connections d ON d.id=p.drive_id AND d.company_id=c.id
          WHERE a.id=e.agent_id AND c.id=e.company_id AND a.active AND m.active AND c.entitled
          AND a.version=p.agent_version AND d.provider='google' AND d.status='connected'
          AND d.id::text=ANY(a.connection_ids) AND (p.action_type=ANY(a.tool_ids) OR p.action_type='change_odoo_task')
          AND (p.action_type IN ('prepare_google_update','create_calendar_event','change_odoo_task') OR
            (g.provider='gmail' AND g.status='connected' AND g.id::text=ANY(a.connection_ids))))`, approval.ID, approval.Digest)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrApprovalUnavailable
	}
	return err
}

func (r DemoExecutions) ListApprovals(ctx context.Context, company, member string, limit, offset int) ([]models.GmailApproval, int, error) {
	const scope = " WHERE e.company_id=$1 AND e.member_id=$2"
	var total int
	if err := r.DB.QueryRow(ctx, "SELECT count(*) FROM demo_gmail_approvals p JOIN demo_executions e ON e.id=p.execution_id"+scope, company, member).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.DB.Query(ctx, gmailApprovalSelect+scope+" ORDER BY e.created_at DESC,e.id LIMIT $3 OFFSET $4", company, member, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []models.GmailApproval{}
	for rows.Next() {
		item, err := scanGmailApproval(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}
