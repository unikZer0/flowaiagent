package repositories

import (
	"bytes"
	"context"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed 002_demo_connections.sql
var connectionSchema string

//go:embed 004_demo_google.sql
var googleProviderSchema string

var ErrConnectionNotFound = errors.New("connection not found")
var ErrConnectionChanged = errors.New("connection is revoked")
var ErrConnectionRequestConflict = errors.New("idempotency key was already used with different input")

type DemoConnection struct{ ID, Label, Status, Provider string }

type DemoConnections struct{ DB *pgxpool.Pool }

func (r DemoConnections) Migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(38031802)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, connectionSchema); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, googleProviderSchema)
		return err
	})
}

func (r DemoConnections) Create(ctx context.Context, company, id, label, requestKey string, credential, digest []byte, providers ...string) (DemoConnection, error) {
	provider := "gemini"
	if len(providers) > 0 {
		provider = providers[0]
	}
	var entry DemoConnection
	err := r.DB.QueryRow(ctx, `INSERT INTO demo_connections (company_id, id, label, credential, request_key, request_digest,provider)
VALUES ($1, $2, $3, $4, $5, $6,$7) ON CONFLICT (company_id, request_key) DO NOTHING RETURNING id, label, status,provider`,
		company, id, label, credential, requestKey, digest, provider).
		Scan(&entry.ID, &entry.Label, &entry.Status, &entry.Provider)
	if errors.Is(err, pgx.ErrNoRows) {
		var savedDigest []byte
		err = r.DB.QueryRow(ctx, `SELECT id, label, status, request_digest,provider FROM demo_connections
WHERE company_id = $1 AND request_key = $2`, company, requestKey).Scan(&entry.ID, &entry.Label, &entry.Status, &savedDigest, &entry.Provider)
		if err == nil && (entry.Provider != provider || !bytes.Equal(savedDigest, digest)) {
			err = ErrConnectionRequestConflict
		}
	}
	return entry, err
}

func (r DemoConnections) List(ctx context.Context, company string, limit, offset int) ([]DemoConnection, int, error) {
	var entries []DemoConnection
	var total int
	err := pgx.BeginTxFunc(ctx, r.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM demo_connections WHERE company_id = $1", company).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, label, status, provider FROM demo_connections
WHERE company_id = $1 ORDER BY id LIMIT $2 OFFSET $3`, company, limit, offset)
		if err != nil {
			return err
		}
		entries, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DemoConnection])
		return err
	})
	return entries, total, err
}

func (r DemoConnections) Credential(ctx context.Context, company, id string) ([]byte, error) {
	var credential []byte
	err := r.DB.QueryRow(ctx, "SELECT credential FROM demo_connections WHERE company_id = $1 AND id = $2 AND provider IN ('gemini','openai')", company, id).Scan(&credential)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, ErrConnectionNotFound
	case err != nil:
		return nil, err
	case credential == nil:
		return nil, ErrConnectionChanged
	}
	return credential, nil
}

func (r DemoConnections) RecordTest(ctx context.Context, company, id, status string) (DemoConnection, error) {
	var entry DemoConnection
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, true); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `UPDATE demo_connections SET status = $3
WHERE company_id = $1 AND id = $2 AND provider IN ('gemini','openai') AND status <> 'revoked' RETURNING id, label, status,provider`,
			company, id, status).Scan(&entry.ID, &entry.Label, &entry.Status, &entry.Provider)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConnectionChanged
		}
		if err != nil || status == "connected" {
			return err
		}
		return deactivateDependentAgents(ctx, tx, company, id)
	})
	return entry, err
}

func (r DemoConnections) SaveGoogle(ctx context.Context, company, id, label string, credential []byte) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, true); err != nil {
			return err
		}
		return saveGoogleConnection(ctx, tx, company, id, label, credential)
	})
}

func saveGoogleConnection(ctx context.Context, tx pgx.Tx, company, id, label string, credential []byte) error {
	return saveOAuthConnection(ctx, tx, company, id, label, "google", credential)
}

func (r DemoConnections) SaveGmail(ctx context.Context, company, id, label string, credential []byte) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, true); err != nil {
			return err
		}
		return saveOAuthConnection(ctx, tx, company, id, label, "gmail", credential)
	})
}

func (r DemoConnections) SaveGoogleWorkspace(ctx context.Context, company, driveID, gmailID string, drive, gmail []byte, grants []string) (string, error) {
	var workerID string
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, true); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO demo_connections
(company_id,id,label,provider,status,credential,request_key,request_digest)
VALUES ($1,$2,'Google Workspace Drive','google','connected',$4,'oauth:' || $2::uuid::text,''::bytea),
       ($1,$3,'Google Workspace Gmail','gmail','connected',$5,'oauth:' || $3::uuid::text,''::bytea)
ON CONFLICT (company_id,request_key) DO UPDATE SET credential=excluded.credential,status='connected'`, company, driveID, gmailID, drive, gmail)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id::text FROM demo_agents WHERE company_id=$1 AND active LIMIT 2", company)
		if err != nil {
			return err
		}
		workers, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(workers) != 1 {
			return err
		}
		workerID = workers[0]
		_, err = tx.Exec(ctx, `UPDATE demo_agents SET connection_ids=ARRAY[$3::text,$4::text],
tool_ids=tool_ids || ARRAY(SELECT id FROM unnest($5::text[]) AS grant_tool(id) WHERE id<>ALL(demo_agents.tool_ids)),
version=version+1
WHERE company_id=$1 AND id=$2 AND (connection_ids IS DISTINCT FROM ARRAY[$3::text,$4::text]
OR NOT (tool_ids @> $5::text[]))`, company, workerID, driveID, gmailID, grants)
		return err
	})
	return workerID, err
}

func saveOAuthConnection(ctx context.Context, tx pgx.Tx, company, id, label, provider string, credential []byte) error {
	_, err := tx.Exec(ctx, `INSERT INTO demo_connections
(company_id,id,label,provider,status,credential,request_key,request_digest)
VALUES ($1,$2,$3,$5,'connected',$4,'oauth:' || $2::uuid::text,''::bytea)`,
		company, id, label, credential, provider)
	return err
}

func (r DemoConnections) SaveGoogleForAgent(ctx context.Context, company, id, label string, credential []byte, agent string, version int64) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, true); err != nil {
			return err
		}
		if err := saveGoogleConnection(ctx, tx, company, id, label, credential); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE demo_agents SET connection_ids=ARRAY[$2::text] ||
			ARRAY(SELECT c.id::text FROM demo_connections c WHERE c.company_id=$1 AND c.provider='gmail'
			AND c.id::text=ANY(demo_agents.connection_ids)),version=version+1
			WHERE company_id=$1 AND id=$3 AND version=$4
			AND EXISTS (SELECT 1 FROM unnest(tool_ids) tool WHERE tool NOT IN ('search_gmail_messages','read_gmail_message','send_gmail_message'))`, company, id, agent, version)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrAgentVersion
		}
		return err
	})
}

func (r DemoConnections) GoogleCredential(ctx context.Context, company, id string, entitled bool) ([]byte, error) {
	return r.oauthCredential(ctx, company, id, "google", entitled)
}

func (r DemoConnections) GmailCredential(ctx context.Context, company, id string, entitled bool) ([]byte, error) {
	return r.oauthCredential(ctx, company, id, "gmail", entitled)
}

func (r DemoConnections) GmailMetadata(ctx context.Context, company, id string) (DemoConnection, error) {
	var result DemoConnection
	err := r.DB.QueryRow(ctx, `SELECT id,label,status,provider FROM demo_connections
WHERE company_id=$1 AND id=$2 AND provider='gmail'`, company, id).Scan(&result.ID, &result.Label, &result.Status, &result.Provider)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrConnectionNotFound
	}
	return result, err
}

func (r DemoConnections) oauthCredential(ctx context.Context, company, id, provider string, entitled bool) ([]byte, error) {
	var credential []byte
	err := r.DB.QueryRow(ctx, `SELECT c.credential FROM demo_connections c JOIN demo_companies d ON d.id=c.company_id
WHERE c.company_id=$1 AND c.id=$2 AND c.provider=$4 AND c.status='connected'
AND (NOT $3::boolean OR d.entitled)`, company, id, entitled, provider).Scan(&credential)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrConnectionNotFound
	}
	return credential, err
}

func (r DemoConnections) ConnectionProvider(ctx context.Context, company, id string) (string, error) {
	var provider string
	err := r.DB.QueryRow(ctx, "SELECT provider FROM demo_connections WHERE company_id=$1 AND id=$2", company, id).Scan(&provider)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrConnectionNotFound
	}
	return provider, err
}

func (r DemoConnections) ConnectedModelCredential(ctx context.Context, company, id string) ([]byte, error) {
	var credential []byte
	err := r.DB.QueryRow(ctx, `SELECT c.credential FROM demo_connections c JOIN demo_companies d ON c.company_id=d.id
WHERE c.company_id=$1 AND c.id=$2 AND c.provider IN ('gemini','openai') AND c.status='connected' AND d.entitled`, company, id).Scan(&credential)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrConnectionNotFound
	}
	return credential, err
}

func (r DemoConnections) Revoke(ctx context.Context, company, id string) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, false); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, `UPDATE demo_connections SET status = 'revoked', credential = NULL
WHERE company_id = $1 AND id = $2`, company, id)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return ErrConnectionNotFound
		}
		return deactivateDependentAgents(ctx, tx, company, id)
	})
}

func deactivateDependentAgents(ctx context.Context, tx pgx.Tx, company, connection string) error {
	_, err := tx.Exec(ctx, `UPDATE demo_agents SET active = false, version = version + 1
WHERE company_id = $1 AND (model_connection_id = $2 OR $2::uuid::text = ANY(connection_ids)) AND active`, company, connection)
	return err
}
