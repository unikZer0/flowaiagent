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
	first, err := auth.ProvisionLineIdentity(ctx, "login-channel", "first-line-subject", "Asia/Bangkok", true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := auth.ProvisionLineIdentity(ctx, "login-channel", "second-line-subject", "Asia/Bangkok", true)
	if err != nil {
		t.Fatal(err)
	}
	repeat, err := auth.ProvisionLineIdentity(ctx, "login-channel", "first-line-subject", "UTC", false)
	if err != nil || repeat.ID != first.ID || repeat.Company != first.Company || !repeat.Entitled {
		t.Fatalf("repeat sign-in did not reuse the existing member and workspace: %v", err)
	}
	if first.Company.ID == company || second.Company.ID == company || first.Company.ID == second.Company.ID {
		t.Fatal("LINE sign-ins shared a workspace")
	}
	if resolved, err := auth.ByID(ctx, second.ID); err != nil || resolved.Company.ID != second.Company.ID {
		t.Fatalf("the LINE member session did not resolve to its workspace: %v", err)
	}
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
	workspaceDrive, workspaceGmail := uuid.NewString(), uuid.NewString()
	grants := []string{"search_drive_files", "read_drive_file", "create_google_document", models.SearchGmailMessages, models.ReadGmailMessage}
	if worker, err := connections.SaveGoogleWorkspace(ctx, company, workspaceDrive, workspaceGmail, []byte{1}, []byte{2}, grants); err != nil || worker != "" {
		t.Fatalf("Workspace consent without an active worker returned %q, %v", worker, err)
	}
	if _, err := connections.SaveGoogleWorkspace(ctx, company, workspaceDrive, workspaceGmail, []byte{3}, []byte{4}, grants); err != nil {
		t.Fatal(err)
	}
	if saved, err := connections.GmailCredential(ctx, company, workspaceGmail, true); err != nil || len(saved) != 1 || saved[0] != 4 {
		t.Fatalf("Workspace re-consent did not update the Gmail credential: %v", err)
	}
	rolledBackDrive := uuid.NewString()
	if _, err := connections.SaveGoogleWorkspace(ctx, other, rolledBackDrive, workspaceGmail, []byte{5}, []byte{6}, grants); err == nil {
		t.Fatal("Workspace consent overwrote a connection in another tenant")
	}
	if _, err := connections.GoogleCredential(ctx, other, rolledBackDrive, true); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("a failed Workspace transaction left a Drive connection: %v", err)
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
	if _, err := agents.Get(ctx, first.Company.ID, entry.ID); !errors.Is(err, ErrAgentNotFound) {
		t.Fatalf("LINE workspace accessed a demo agent: %v", err)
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
	executions := DemoExecutions{DB: pool}
	if err := executions.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	line := DemoLine{DB: pool}
	if err := line.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	item := ClaimedExecution{ID: uuid.NewString(), CompanyID: company, MemberID: member.ID, AgentID: entry.ID}
	writes := 0
	cacheInput := func() error { writes++; return nil }
	queued, err := executions.Submit(ctx, item, "message-once", []byte{1}, cacheInput)
	if err != nil || queued.Status != "queued" {
		t.Fatalf("message submission failed: %v", err)
	}
	retried, err := executions.Submit(ctx, item, "message-once", []byte{1}, cacheInput)
	if err != nil || retried.ID != queued.ID || writes != 1 {
		t.Fatalf("idempotent message submission failed: %v", err)
	}
	if _, err := executions.Submit(ctx, item, "message-once", []byte{2}, cacheInput); !errors.Is(err, ErrExecutionConflict) {
		t.Fatalf("mismatched message retry returned %v", err)
	}
	if _, err := executions.Get(ctx, other, member.ID, queued.ID); !errors.Is(err, ErrExecutionMissing) {
		t.Fatalf("cross-tenant execution access returned %v", err)
	}
	claim, err := executions.Claim(ctx)
	if err != nil || claim != item {
		t.Fatalf("worker claim failed: %v", err)
	}
	if _, err := executions.Claim(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("execution was claimable twice: %v", err)
	}
	if _, err := executions.Cancel(ctx, company, member.ID, queued.ID); err != nil {
		t.Fatal(err)
	}
	if stopped, err := executions.CancelRequested(ctx, queued.ID); err != nil || !stopped {
		t.Fatalf("worker could not observe cancellation: %v", err)
	}
	if err := executions.Finish(ctx, queued.ID, "completed", "", "", false); err != nil {
		t.Fatal(err)
	}
	if finished, err := executions.Get(ctx, company, member.ID, queued.ID); err != nil || finished.Status != "cancelled" {
		t.Fatalf("cancellation lost the finish race: %v", err)
	}
	testLineExecution(t, ctx, line, executions, item)
	newGoogleID := uuid.NewString()
	staleGoogleID := uuid.NewString()
	if err := connections.SaveGoogleForAgent(ctx, company, staleGoogleID, "Stale Drive", []byte{3}, entry.ID, active.Version-1); !errors.Is(err, ErrAgentVersion) {
		t.Fatalf("stale worker accepted a new Drive connection: %v", err)
	}
	if _, err := connections.GoogleCredential(ctx, company, staleGoogleID, true); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("failed update left a Google connection: %v", err)
	}
	if err := connections.SaveGoogleForAgent(ctx, company, newGoogleID, "All Drive", []byte{3}, entry.ID, active.Version); err != nil {
		t.Fatal(err)
	}
	connected, err := agents.Get(ctx, company, entry.ID)
	if err != nil || !connected.Active || connected.Version != active.Version+1 || len(connected.ConnectionIDs) != 1 || connected.ConnectionIDs[0] != newGoogleID {
		t.Fatalf("worker did not retain its active state with the new connection: %v", err)
	}
	googleID = newGoogleID
	mailboxID, foreignMailbox := uuid.NewString(), uuid.NewString()
	if err := connections.SaveGmail(ctx, company, mailboxID, "Gmail", []byte{4}); err != nil {
		t.Fatal(err)
	}
	if err := connections.SaveGmail(ctx, other, foreignMailbox, "Foreign Gmail", []byte{5}); err != nil {
		t.Fatal(err)
	}
	gmailInput := connected.AgentInput
	gmailInput.ToolIDs = append(gmailInput.ToolIDs, models.SearchGmailMessages, models.ReadGmailMessage, models.SendGmailMessage)
	gmailInput.ConnectionIDs = []string{googleID, foreignMailbox}
	if _, err := agents.Update(ctx, company, entry.ID, connected.Version, gmailInput); !errors.Is(err, ErrAgentConnection) {
		t.Fatalf("cross-tenant Gmail grant returned %v", err)
	}
	gmailInput.ConnectionIDs = []string{googleID}
	if _, err := agents.Update(ctx, company, entry.ID, connected.Version, gmailInput); !errors.Is(err, ErrAgentConnection) {
		t.Fatalf("Gmail tools without a mailbox returned %v", err)
	}
	gmailInput.ConnectionIDs = append(gmailInput.ConnectionIDs, mailboxID)
	withGmail, err := agents.Update(ctx, company, entry.ID, connected.Version, gmailInput)
	if err != nil || !withGmail.Active || len(withGmail.ConnectionIDs) != 2 {
		t.Fatalf("worker could not bind Drive and Gmail together: %v", err)
	}
	worker, err := connections.SaveGoogleWorkspace(ctx, company, workspaceDrive, workspaceGmail, []byte{3}, []byte{4}, grants)
	if err != nil || worker != entry.ID {
		t.Fatalf("Workspace consent did not assign the sole active worker: %q, %v", worker, err)
	}
	assigned, err := agents.Get(ctx, company, entry.ID)
	if err != nil || assigned.Version != withGmail.Version+1 || !assigned.Active ||
		len(assigned.ConnectionIDs) != 2 || assigned.ConnectionIDs[0] != workspaceDrive || assigned.ConnectionIDs[1] != workspaceGmail || len(assigned.ToolIDs) != len(grants)+1 {
		t.Fatalf("Workspace did not preserve the worker and attach both connections: %v", err)
	}
	if _, err := connections.SaveGoogleWorkspace(ctx, company, workspaceDrive, workspaceGmail, []byte{3}, []byte{4}, grants); err != nil {
		t.Fatal(err)
	}
	repeated, err := agents.Get(ctx, company, entry.ID)
	if err != nil || repeated.Version != assigned.Version {
		t.Fatalf("unchanged Workspace consent incremented the worker version: %v", err)
	}
	secondWorker, err := agents.Create(ctx, company, "second-worker", []byte{8}, assigned.AgentInput, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agents.Activate(ctx, company, secondWorker.ID, secondWorker.Version, true, assigned.Model); err != nil {
		t.Fatal(err)
	}
	if worker, err := connections.SaveGoogleWorkspace(ctx, company, workspaceDrive, workspaceGmail, []byte{3}, []byte{4}, grants); err != nil || worker != "" {
		t.Fatalf("Workspace consent selected a worker ambiguously: %q, %v", worker, err)
	}
	googleID = workspaceDrive
	testGmailApproval(t, ctx, executions, item, assigned, workspaceDrive, workspaceGmail, other)
	testTaskOccurrences(t, ctx, executions, item, workspaceDrive)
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
	if err != nil || after.Active || after.Version != assigned.Version+1 {
		t.Fatalf("revocation did not deactivate dependent agent: %+v, %v", after, err)
	}
}

func testTaskOccurrences(t *testing.T, ctx context.Context, store DemoExecutions, item ClaimedExecution, driveID string) {
	t.Helper()
	first := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	task, err := store.SaveTask(ctx, models.Task{ID: uuid.NewString(), CompanyID: item.CompanyID, MemberID: item.MemberID,
		DriveID: driveID, FileID: "private-instructions", Digest: "fixture", NextRunAt: &first,
		TaskInput: models.TaskInput{AgentID: item.AgentID, Title: "Fixture", Schedule: models.Schedule{Kind: "recurring", Cron: "* * * * *", Timezone: "UTC"}}})
	if err != nil {
		t.Fatal(err)
	}
	next := func(task models.Task) *time.Time { n := task.NextRunAt.Add(time.Minute); return &n }
	started := first.Add(-time.Second)
	for i := range 3 {
		due := first.Add(time.Duration(i) * time.Minute)
		for range 2 {
			if err := store.DueTask(ctx, due, started, next); err != nil {
				t.Fatal(err)
			}
		}
		run, err := store.Claim(ctx)
		if err != nil || run.TaskID != task.ID {
			t.Fatalf("scheduled occurrence %d was not claimed: %v", i, err)
		}
		if _, err := store.Claim(ctx); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("duplicate occurrence: %v", err)
		}
		if _, err := store.RunTaskNow(ctx, item.CompanyID, item.MemberID, task.ID, "overlap"); !errors.Is(err, ErrTaskState) {
			t.Fatalf("overlap was allowed: %v", err)
		}
		if err := store.Finish(ctx, run.ID, "completed", "", "", false); err != nil {
			t.Fatal(err)
		}
	}
	resumed := first.Add(4 * time.Minute)
	if err := store.DueTask(ctx, resumed, resumed, func(models.Task) *time.Time { n := resumed.Add(time.Minute); return &n }); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Claim(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("scheduler caught up on an old write: %v", err)
	}
	if _, err := store.DB.Exec(ctx, "UPDATE demo_companies SET entitled=false WHERE id=$1", item.CompanyID); err != nil {
		t.Fatal(err)
	}
	if err := store.DueTask(ctx, resumed.Add(time.Minute), resumed, next); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Claim(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expired entitlement queued a task: %v", err)
	}
	if _, err := store.DB.Exec(ctx, "UPDATE demo_companies SET entitled=true WHERE id=$1", item.CompanyID); err != nil {
		t.Fatal(err)
	}
	current, err := store.Task(ctx, item.CompanyID, item.MemberID, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	current.Status, current.NextRunAt = "paused", nil
	if _, err := store.UpdateTask(ctx, current, current.Version, "active", false); err != nil {
		t.Fatal(err)
	}
	if err := store.DueTask(ctx, resumed.Add(2*time.Minute), resumed, next); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Claim(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("paused assignment was queued: %v", err)
	}
}

func testGmailApproval(t *testing.T, ctx context.Context, store DemoExecutions, item ClaimedExecution, agent models.Agent, drive, gmail, other string) {
	t.Helper()
	item.ID = uuid.NewString()
	if _, err := store.Submit(ctx, item, "gmail-approval", []byte{4}, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Claim(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.PrepareGmailApproval(ctx, models.GmailApproval{ID: item.ID, DriveID: drive, GmailID: gmail, AgentVersion: agent.Version, ProposalRef: "private-doc", Digest: "approved-digest"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(ctx, item.ID, "waiting_for_approval", "", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GmailApproval(ctx, other, item.MemberID, item.ID); !errors.Is(err, ErrApprovalUnavailable) {
		t.Fatalf("cross-tenant approval returned %v", err)
	}
	approval, err := store.GmailApproval(ctx, item.CompanyID, item.MemberID, item.ID)
	if err != nil || approval.Status != "pending" {
		t.Fatalf("approval wasn't pending: %v", err)
	}
	changed := approval
	changed.Digest = "changed-digest"
	if err := store.DecideGmailApproval(ctx, changed, "approve"); !errors.Is(err, ErrApprovalUnavailable) {
		t.Fatalf("changed proposal returned %v", err)
	}
	if err := store.DecideGmailApproval(ctx, approval, "approve"); err != nil {
		t.Fatal(err)
	}
	if err := store.DecideGmailApproval(ctx, approval, "approve"); !errors.Is(err, ErrApprovalUnavailable) {
		t.Fatalf("approval replay returned %v", err)
	}
	if _, err := store.Claim(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.ConsumeGmailApproval(ctx, approval); err != nil {
		t.Fatal(err)
	}
	if err := store.ConsumeGmailApproval(ctx, approval); !errors.Is(err, ErrApprovalUnavailable) {
		t.Fatalf("send replay returned %v", err)
	}
	if err := store.Finish(ctx, item.ID, "completed", "", "", true); err != nil {
		t.Fatal(err)
	}
}

func testLineExecution(t *testing.T, ctx context.Context, line DemoLine, executions DemoExecutions, item ClaimedExecution) {
	t.Helper()
	connection, err := line.Create(ctx, item.CompanyID, uuid.NewString(), "Synthetic LINE", "line-connection", []byte{1}, []byte{2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := line.Verify(ctx, item.CompanyID, connection.ID, true); err != nil {
		t.Fatal(err)
	}
	item.ID, item.LineConnection, item.LineUser = uuid.NewString(), connection.ID, "fixture-line-user"
	cacheWrites := 0
	cache := func() error { cacheWrites++; return nil }
	if _, err := executions.Submit(ctx, item, "line:event", []byte{1}, cache); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("unbound submission returned %v", err)
	}
	digest := []byte("fixture-digest")
	if err := line.IssueNonce(ctx, item.CompanyID, item.MemberID, item.AgentID, connection.ID, item.LineUser, digest); err != nil {
		t.Fatal(err)
	}
	if err := line.Bind(ctx, item.CompanyID, connection.ID, "another-user", digest); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("incorrect LINE identity returned %v", err)
	}
	if err := line.Bind(ctx, item.CompanyID, connection.ID, item.LineUser, digest); err != nil {
		t.Fatal(err)
	}
	if err := line.Bind(ctx, item.CompanyID, connection.ID, "another-user", digest); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("binding replay returned %v", err)
	}
	queued, err := executions.Submit(ctx, item, "line:event", []byte{1}, cache)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := executions.Submit(ctx, item, "line:event", []byte{1}, cache)
	if err != nil || replayed.ID != queued.ID || cacheWrites != 1 {
		t.Fatalf("webhook redelivery was not deduplicated: %v", err)
	}
	claimed, err := executions.Claim(ctx)
	if err != nil || claimed != item {
		t.Fatalf("LINE execution was not claimed: %v", err)
	}
	if err := executions.Finish(ctx, item.ID, "completed", "https://example.invalid/report", "", false); err != nil {
		t.Fatal(err)
	}
	delivery, status, link, _, err := line.ClaimDelivery(ctx)
	if err != nil || delivery != item || status != "completed" || link != "https://example.invalid/report" {
		t.Fatalf("LINE result was not available for delivery: %v", err)
	}
	if err := line.FinishDelivery(ctx, item.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := line.ClaimDelivery(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("finished delivery was claimed again: %v", err)
	}
}
