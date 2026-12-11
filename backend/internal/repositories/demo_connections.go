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

var ErrConnectionNotFound = errors.New("connection not found")
var ErrConnectionChanged = errors.New("connection is revoked")
var ErrConnectionRequestConflict = errors.New("idempotency key was already used with different input")

type DemoConnection struct {
	ID, Label, Status string
}

type DemoConnections struct{ DB *pgxpool.Pool }

func (r DemoConnections) Migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(38031802)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, connectionSchema)
		return err
	})
}

func (r DemoConnections) Create(ctx context.Context, company, id, label, requestKey string, credential, digest []byte) (DemoConnection, error) {
	var entry DemoConnection
	err := r.DB.QueryRow(ctx, `INSERT INTO demo_connections (company_id, id, label, credential, request_key, request_digest)
VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (company_id, request_key) DO NOTHING RETURNING id, label, status`,
		company, id, label, credential, requestKey, digest).
		Scan(&entry.ID, &entry.Label, &entry.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		var savedDigest []byte
		err = r.DB.QueryRow(ctx, `SELECT id, label, status, request_digest FROM demo_connections
WHERE company_id = $1 AND request_key = $2`, company, requestKey).Scan(&entry.ID, &entry.Label, &entry.Status, &savedDigest)
		if err == nil && !bytes.Equal(savedDigest, digest) {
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
		rows, err := tx.Query(ctx, `SELECT id, label, status FROM demo_connections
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
	err := r.DB.QueryRow(ctx, "SELECT credential FROM demo_connections WHERE company_id = $1 AND id = $2", company, id).Scan(&credential)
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
WHERE company_id = $1 AND id = $2 AND status <> 'revoked' RETURNING id, label, status`,
			company, id, status).Scan(&entry.ID, &entry.Label, &entry.Status)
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
WHERE company_id = $1 AND model_connection_id = $2 AND active`, company, connection)
	return err
}
