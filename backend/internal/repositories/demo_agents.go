package repositories

import (
	"bytes"
	"context"
	_ "embed"
	"errors"

	"flow-ai-workforce/backend/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed 003_demo_agents.sql
var agentSchema string

var (
	ErrAgentNotFound           = errors.New("agent not found")
	ErrAgentVersion            = errors.New("agent version changed; load the current version and retry")
	ErrAgentQuota              = errors.New("demo agent quota reached")
	ErrAgentConnection         = errors.New("select a model connection owned by your company")
	ErrAgentConnectionInactive = errors.New("test the model connection successfully before activation")
	ErrAgentEntitlement        = errors.New("active demo entitlement required")
	ErrAgentRequestConflict    = errors.New("idempotency key was already used with different input")
)

type DemoAgents struct{ DB *pgxpool.Pool }

func (r DemoAgents) Migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(38031803)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, agentSchema)
		return err
	})
}

const agentColumns = "id, name, instructions, model_connection_id, model, tool_ids, connection_ids, active, version"

func scanDemoAgent(row pgx.Row) (models.Agent, error) {
	var agent models.Agent
	err := row.Scan(&agent.ID, &agent.Name, &agent.Instructions, &agent.ModelConnectionID,
		&agent.Model, &agent.ToolIDs, &agent.ConnectionIDs, &agent.Active, &agent.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrAgentNotFound
	}
	return agent, err
}

func (r DemoAgents) Get(ctx context.Context, company, id string) (models.Agent, error) {
	return scanDemoAgent(r.DB.QueryRow(ctx, "SELECT "+agentColumns+" FROM demo_agents WHERE company_id = $1 AND id = $2 AND deleted_at IS NULL", company, id))
}

func (r DemoAgents) List(ctx context.Context, company string, limit, offset int) ([]models.Agent, int, error) {
	result := make([]models.Agent, 0)
	var total int
	err := pgx.BeginTxFunc(ctx, r.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM demo_agents WHERE company_id = $1 AND deleted_at IS NULL", company).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT "+agentColumns+" FROM demo_agents WHERE company_id = $1 AND deleted_at IS NULL ORDER BY id LIMIT $2 OFFSET $3", company, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			entry, err := scanDemoAgent(rows)
			if err != nil {
				return err
			}
			result = append(result, entry)
		}
		return rows.Err()
	})
	return result, total, err
}

func lockDemoCompany(ctx context.Context, tx pgx.Tx, company string, entitled bool) error {
	var active bool
	err := tx.QueryRow(ctx, "SELECT entitled FROM demo_companies WHERE id = $1 FOR UPDATE", company).Scan(&active)
	if err == nil && entitled && !active {
		return ErrAgentEntitlement
	}
	return err
}

func checkAgentConnection(ctx context.Context, tx pgx.Tx, company, id, model string, active bool) error {
	var status, provider string
	err := tx.QueryRow(ctx, "SELECT status,provider FROM demo_connections WHERE company_id = $1 AND id = $2 AND provider IN ('gemini','openai')", company, id).Scan(&status, &provider)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAgentConnection
	}
	if err == nil && (provider == "openai") != (model == models.OpenAIModel) {
		return ErrAgentConnection
	}
	if err == nil && active && status != "connected" {
		return ErrAgentConnectionInactive
	}
	return err
}

func checkToolConnections(ctx context.Context, tx pgx.Tx, company string, input models.AgentInput) error {
	connected := map[string]bool{}
	for _, id := range input.ConnectionIDs {
		var provider string
		err := tx.QueryRow(ctx, `SELECT provider FROM demo_connections
WHERE company_id=$1 AND id=$2 AND provider IN ('google','gmail') AND status='connected'`, company, id).Scan(&provider)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAgentConnection
		}
		if err != nil {
			return err
		}
		if connected[provider] {
			return ErrAgentConnection
		}
		connected[provider] = true
	}
	gmailGranted := false
	for _, id := range input.ToolIDs {
		if id == models.SendGmailMessage && !connected["google"] {
			return ErrAgentConnection
		}
		provider := "google"
		if models.IsGmailTool(id) {
			provider = "gmail"
			gmailGranted = true
		}
		if !connected[provider] {
			return ErrAgentConnection
		}
	}
	if connected["gmail"] && !gmailGranted {
		return ErrAgentConnection
	}
	return nil
}

func (r DemoAgents) HasGoogleConnection(ctx context.Context, company string) (bool, error) {
	return r.HasToolConnection(ctx, company, "google")
}

func (r DemoAgents) HasToolConnection(ctx context.Context, company, provider string) (bool, error) {
	var available bool
	err := r.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM demo_connections
WHERE company_id=$1 AND provider=$2 AND status='connected')`, company, provider).Scan(&available)
	return available, err
}

func (r DemoAgents) Create(ctx context.Context, company, key string, digest []byte, input models.AgentInput, quota int) (models.Agent, error) {
	var result models.Agent
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, true); err != nil {
			return err
		}
		var previousID string
		var previousDigest []byte
		err := tx.QueryRow(ctx, "SELECT id, request_digest FROM demo_agents WHERE company_id = $1 AND request_key = $2", company, key).
			Scan(&previousID, &previousDigest)
		if err == nil {
			if !bytes.Equal(previousDigest, digest) {
				return ErrAgentRequestConflict
			}
			result, err = scanDemoAgent(tx.QueryRow(ctx, "SELECT "+agentColumns+" FROM demo_agents WHERE company_id = $1 AND id = $2 AND deleted_at IS NULL", company, previousID))
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM demo_agents WHERE company_id = $1 AND deleted_at IS NULL", company).Scan(&count); err != nil {
			return err
		}
		if count >= quota {
			return ErrAgentQuota
		}
		if err := checkAgentConnection(ctx, tx, company, input.ModelConnectionID, input.Model, false); err != nil {
			return err
		}
		if err := checkToolConnections(ctx, tx, company, input); err != nil {
			return err
		}
		result, err = scanDemoAgent(tx.QueryRow(ctx, `INSERT INTO demo_agents
(company_id, name, instructions, model_connection_id, model, tool_ids, connection_ids, request_key, request_digest)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+agentColumns,
			company, input.Name, input.Instructions, input.ModelConnectionID, input.Model, input.ToolIDs, input.ConnectionIDs, key, digest))
		return err
	})
	return result, err
}

func (r DemoAgents) Update(ctx context.Context, company, id string, version int64, input models.AgentInput) (models.Agent, error) {
	return r.mutate(ctx, company, id, version, true, func(tx pgx.Tx, current models.Agent) (models.Agent, error) {
		if err := checkAgentConnection(ctx, tx, company, input.ModelConnectionID, input.Model, current.Active); err != nil {
			return models.Agent{}, err
		}
		if err := checkToolConnections(ctx, tx, company, input); err != nil {
			return models.Agent{}, err
		}
		return scanDemoAgent(tx.QueryRow(ctx, `UPDATE demo_agents
SET name=$3, instructions=$4, model_connection_id=$5, model=$6, tool_ids=$7, connection_ids=$8, version=version+1
WHERE company_id=$1 AND id=$2 RETURNING `+agentColumns,
			company, id, input.Name, input.Instructions, input.ModelConnectionID, input.Model, input.ToolIDs, input.ConnectionIDs))
	})
}

func (r DemoAgents) Activate(ctx context.Context, company, id string, version int64, active bool, model string) (models.Agent, error) {
	return r.mutate(ctx, company, id, version, active, func(tx pgx.Tx, current models.Agent) (models.Agent, error) {
		if active {
			if current.Model != model && current.Model != models.OpenAIModel {
				return models.Agent{}, ErrAgentConnectionInactive
			}
			if err := checkAgentConnection(ctx, tx, company, current.ModelConnectionID, current.Model, true); err != nil {
				return models.Agent{}, err
			}
			if err := checkToolConnections(ctx, tx, company, current.AgentInput); err != nil {
				return models.Agent{}, err
			}
		}
		return scanDemoAgent(tx.QueryRow(ctx, `UPDATE demo_agents SET active=$3, version=version+1
WHERE company_id=$1 AND id=$2 RETURNING `+agentColumns, company, id, active))
	})
}

func (r DemoAgents) mutate(ctx context.Context, company, id string, version int64, entitled bool,
	change func(pgx.Tx, models.Agent) (models.Agent, error)) (models.Agent, error) {
	var result models.Agent
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := lockDemoCompany(ctx, tx, company, entitled); err != nil {
			return err
		}
		current, err := scanDemoAgent(tx.QueryRow(ctx, "SELECT "+agentColumns+" FROM demo_agents WHERE company_id=$1 AND id=$2 AND deleted_at IS NULL", company, id))
		if err != nil {
			return err
		}
		if current.Version != version {
			return ErrAgentVersion
		}
		result, err = change(tx, current)
		return err
	})
	return result, err
}
