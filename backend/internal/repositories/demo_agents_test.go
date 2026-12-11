package repositories

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"flow-ai-workforce/backend/internal/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDemoAgentsPostgres(t *testing.T) {
	dsn := os.Getenv("DEMO_AGENTS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set DEMO_AGENTS_TEST_DATABASE_URL to run the isolated PostgreSQL test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("could not connect to test PostgreSQL (%T)", err)
	}
	defer admin.Close(context.Background())
	schema := "agent_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	schemaSQL := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schemaSQL); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+schemaSQL+" CASCADE"); err != nil {
			t.Errorf("could not remove isolated test schema: %v", err)
		}
	}()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("invalid test PostgreSQL configuration (%T)", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("could not open test PostgreSQL pool (%T)", err)
	}
	defer pool.Close()
	auth := DemoAuth{DB: pool, Email: "agent-test@example.invalid"}
	if err := auth.Provision(ctx, auth.Email, "unused", "Agent Test", "Asia/Bangkok", true); err != nil {
		t.Fatal(err)
	}
	member, err := auth.ByEmail(ctx, auth.Email)
	if err != nil {
		t.Fatal(err)
	}
	company := member.Company.ID
	var other string
	if err := pool.QueryRow(ctx, "INSERT INTO demo_companies (name,timezone,entitled) VALUES ('Other','UTC',true) RETURNING id").Scan(&other); err != nil {
		t.Fatal(err)
	}
	connections := DemoConnections{DB: pool}
	agents := DemoAgents{DB: pool}
	if err := connections.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := agents.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	googleID := uuid.NewString()
	if err := connections.SaveGoogle(ctx, company, googleID, "Synthetic Google", []byte{2}); err != nil {
		t.Fatal(err)
	}
	if _, err := connections.GoogleCredential(ctx, other, googleID, true); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("cross-tenant Google credential lookup produced %v", err)
	}
	if available, err := agents.HasGoogleConnection(ctx, company); err != nil || !available {
		t.Fatalf("connected Google workspace was not available: %v", err)
	}
	conn, err := connections.Create(ctx, company, uuid.NewString(), "Synthetic", "connection-request", []byte{1}, []byte{1})
	if err != nil {
		t.Fatal(err)
	}
	input := models.AgentInput{
		Name: "Fixture agent", Instructions: "Summarize sample text.", ModelConnectionID: conn.ID,
		Model: "fixture-model", ToolIDs: []string{"search_drive_files"}, ConnectionIDs: []string{googleID},
	}
	if _, err := agents.Create(ctx, other, "foreign", []byte{1}, input, 1); !errors.Is(err, ErrAgentConnection) {
		t.Fatalf("cross-tenant connection produced %v", err)
	}
	entry, err := agents.Create(ctx, company, "agent-request", []byte{1}, input, 1)
	if err != nil || entry.Active || entry.Version != 1 {
		t.Fatalf("invalid initial agent state: %+v, %v", entry, err)
	}
	replay, err := agents.Create(ctx, company, "agent-request", []byte{1}, input, 1)
	if err != nil || replay.ID != entry.ID {
		t.Fatalf("idempotent replay failed: %v", err)
	}
	if _, err := agents.Create(ctx, company, "agent-request", []byte{2}, input, 1); !errors.Is(err, ErrAgentRequestConflict) {
		t.Fatalf("idempotency conflict produced %v", err)
	}
	if _, err := agents.Create(ctx, company, "another", []byte{1}, input, 1); !errors.Is(err, ErrAgentQuota) {
		t.Fatalf("quota exceeded produced %v", err)
	}
	if _, err := agents.Get(ctx, other, entry.ID); !errors.Is(err, ErrAgentNotFound) {
		t.Fatalf("cross-tenant read produced %v", err)
	}
	if _, err := agents.Activate(ctx, company, entry.ID, entry.Version, true, input.Model); !errors.Is(err, ErrAgentConnectionInactive) {
		t.Fatalf("pending connection activation produced %v", err)
	}
	if _, err := connections.RecordTest(ctx, company, conn.ID, "connected"); err != nil {
		t.Fatal(err)
	}
	input.Name = "Updated fixture"
	updated, err := agents.Update(ctx, company, entry.ID, entry.Version, input)
	if err != nil || updated.Version != 2 || updated.Name != input.Name {
		t.Fatalf("update failed: %+v, %v", updated, err)
	}
	if _, err := agents.Activate(ctx, company, entry.ID, entry.Version, true, input.Model); !errors.Is(err, ErrAgentVersion) {
		t.Fatalf("stale activation produced %v", err)
	}
	active, err := agents.Activate(ctx, company, entry.ID, updated.Version, true, input.Model)
	if err != nil || !active.Active || active.Version != 3 {
		t.Fatalf("activation failed: %+v, %v", active, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE demo_companies SET entitled=false WHERE id=$1", company); err != nil {
		t.Fatal(err)
	}
	if _, err := agents.Activate(ctx, company, entry.ID, active.Version, true, input.Model); !errors.Is(err, ErrAgentEntitlement) {
		t.Fatalf("inactive entitlement produced %v", err)
	}
	if _, err := connections.GoogleCredential(ctx, company, googleID, true); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("inactive entitlement Google credential lookup produced %v", err)
	}
	if err := connections.Revoke(ctx, company, googleID); err != nil {
		t.Fatal(err)
	}
	after, err := agents.Get(ctx, company, entry.ID)
	if err != nil || after.Active || after.Version != 4 {
		t.Fatalf("revocation did not deactivate dependent agent: %+v, %v", after, err)
	}
}
