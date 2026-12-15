package repositories

import (
	"context"
	"crypto/hmac"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed 006_demo_line.sql
var lineSchema string

type DemoLine struct{ DB *pgxpool.Pool }

func (r DemoLine) Migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(38031806)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, lineSchema)
		return err
	})
}

func (r DemoLine) Create(ctx context.Context, company, id, label, key string, ciphertext, digest []byte) (DemoConnection, error) {
	var item DemoConnection
	var saved []byte
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO demo_connections
            (company_id,id,label,provider,status,request_key,credential,request_digest)
            VALUES ($1,$2,$3,'line','pending',$4,$5,$6) ON CONFLICT (company_id,request_key) DO NOTHING`,
			company, id, label, key, ciphertext, digest); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT id,label,status,provider,request_digest FROM demo_connections
            WHERE company_id=$1 AND request_key=$2`, company, key).Scan(&item.ID, &item.Label, &item.Status, &item.Provider, &saved)
		if err == nil && (item.Provider != "line" || !hmac.Equal(saved, digest)) {
			return ErrConnectionRequestConflict
		}
		return err
	})
	return item, err
}

func (r DemoLine) Credential(ctx context.Context, id string, connected bool) (company string, ciphertext []byte, err error) {
	err = r.DB.QueryRow(ctx, `SELECT company_id,credential FROM demo_connections
        WHERE id=$1 AND provider='line' AND status<>'revoked' AND (NOT $2 OR status='connected')`, id, connected).Scan(&company, &ciphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrConnectionNotFound
	}
	return
}

func (r DemoLine) Verify(ctx context.Context, company, id string, valid bool) (DemoConnection, error) {
	item := DemoConnection{Provider: "line"}
	err := r.DB.QueryRow(ctx, `UPDATE demo_connections SET status=CASE WHEN $3 THEN 'connected' ELSE 'invalid' END
        WHERE company_id=$1 AND id=$2 AND provider='line' AND status<>'revoked' RETURNING id,label,status`,
		company, id, valid).Scan(&item.ID, &item.Label, &item.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrConnectionNotFound
	}
	return item, err
}

func (r DemoLine) IssueNonce(ctx context.Context, company, member, agent, connection, user string, digest []byte) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM demo_line_codes WHERE expires_at<=now() OR (connection_id=$1 AND member_id=$2)`, connection, member); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO demo_line_codes (digest,connection_id,member_id,agent_id,expires_at,line_user)
            SELECT $5,c.id,$2,a.id,now()+interval '10 minutes',$6
            FROM demo_connections c JOIN demo_agents a ON a.company_id=c.company_id
            WHERE c.company_id=$1 AND c.id=$4 AND c.provider='line' AND c.status='connected' AND a.id=$3 AND a.active`,
			company, member, agent, connection, digest, user)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrConnectionNotFound
		}
		return err
	})
}

func (r DemoLine) Bind(ctx context.Context, company, connection, user string, digest []byte) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, true); err != nil {
			return err
		}
		var member, agent string
		err := tx.QueryRow(ctx, `DELETE FROM demo_line_codes n USING demo_connections c,demo_members m,demo_agents a
            WHERE n.digest=$1 AND n.connection_id=$2 AND n.line_user=$3 AND n.expires_at>now()
            AND c.id=n.connection_id AND c.company_id=$4 AND c.status='connected'
            AND m.id=n.member_id AND m.company_id=c.company_id AND m.active
            AND a.id=n.agent_id AND a.company_id=c.company_id AND a.active
            RETURNING n.member_id,n.agent_id`, digest, connection, user, company).Scan(&member, &agent)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM demo_line_bindings WHERE connection_id=$1 AND member_id=$2`, connection, member); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO demo_line_bindings VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, connection, user, member, agent)
		if err == nil && tag.RowsAffected() != 1 {
			return pgx.ErrNoRows
		}
		return err
	})
}

func (r DemoLine) Binding(ctx context.Context, connection, user string) (member, agent string, err error) {
	err = r.DB.QueryRow(ctx, `SELECT member_id,agent_id FROM demo_line_bindings WHERE connection_id=$1 AND line_user=$2`, connection, user).Scan(&member, &agent)
	return
}

func (r DemoLine) Unlink(ctx context.Context, connection, user string) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM demo_line_codes WHERE connection_id=$1 AND line_user=$2", connection, user); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM demo_line_bindings WHERE connection_id=$1 AND line_user=$2", connection, user)
		return err
	})
}

func (r DemoLine) ClaimDelivery(ctx context.Context) (item ClaimedExecution, status, link, code string, err error) {
	err = r.DB.QueryRow(ctx, `WITH next AS (
        SELECT id FROM demo_executions WHERE line_connection_id IS NOT NULL AND NOT line_delivered AND line_delivery_error IS NULL
        AND status NOT IN ('queued','running') AND (created_at>now()-interval '30 minutes' OR EXISTS (
          SELECT 1 FROM demo_gmail_approvals p WHERE p.execution_id=demo_executions.id AND p.decided_at>now()-interval '30 minutes'
        ))
        AND (line_delivery_at IS NULL OR line_delivery_at<=now()) ORDER BY created_at,id LIMIT 1 FOR UPDATE SKIP LOCKED
    ) UPDATE demo_executions e SET line_delivery_at=now()+interval '30 seconds' FROM next WHERE e.id=next.id
    RETURNING e.id,company_id,member_id,agent_id,line_connection_id,line_user,status,coalesce(result_ref,''),coalesce(error_code,'')`).
		Scan(&item.ID, &item.CompanyID, &item.MemberID, &item.AgentID, &item.LineConnection, &item.LineUser, &status, &link, &code)
	return
}

func (r DemoLine) FinishDelivery(ctx context.Context, id, failure string) error {
	_, err := r.DB.Exec(ctx, "UPDATE demo_executions SET line_delivered=($2=''),line_delivery_error=NULLIF($2,'') WHERE id=$1", id, failure)
	return err
}

func (r DemoLine) FinishDeliveryState(ctx context.Context, id, status, failure string) error {
	_, err := r.DB.Exec(ctx, "UPDATE demo_executions SET line_delivered=($3=''),line_delivery_error=NULLIF($3,'') WHERE id=$1 AND status=$2", id, status, failure)
	return err
}

func (r DemoLine) CanRun(ctx context.Context, item ClaimedExecution) (bool, error) {
	var allowed bool
	err := r.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM demo_line_bindings b JOIN demo_connections c ON c.id=b.connection_id
WHERE c.id=$1 AND c.company_id=$2 AND c.status='connected' AND b.member_id=$3 AND b.agent_id=$4 AND b.line_user=$5)`,
		item.LineConnection, item.CompanyID, item.MemberID, item.AgentID, item.LineUser).Scan(&allowed)
	return allowed, err
}
