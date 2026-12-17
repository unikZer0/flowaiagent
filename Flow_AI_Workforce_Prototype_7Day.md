# Flow AI Workforce — 7-Day Functional Prototype
Version 1.0 | Codex implementation scope | 9 December 2026 | Proposed prototype baseline

## 0. Instructions for the coding agent

Implement a functional, demo-only vertical slice of the general-purpose AI Worker platform in seven days. This document narrows the V1.6 product scope for pitching; it does not replace the full product specification or its production release gates.

Read these files at the repository root before changing code:
- `cleanstructure-go.md` — authoritative code organization and response/error conventions.
- `system-analysis-web-skill.md` — evidence-based analysis and traceability.
- `Flow_AI_Workforce_EN.md` / `Flow_AI_Workforce_TH.md` (V1.6) — product requirements.
- `Flow_AI_Workforce_API.yml` (V1.6) — canonical proposed API contract.
- `Flow_AI_Workforce_Agile_Scrum_UserCentered.md` — user-centered backlog.
- Existing `AGENTS.md`, dependency manifests, migrations, routes, tests, and configuration examples, if present.

Do not assume those specifications describe implemented code. Inspect actual source first. If a required API or auth mechanism is missing from the contract, document a proposed addition and obtain approval before changing the canonical contract. Do not silently invent routes, fields or provider SDK signatures. Use the existing code and naming where compatible. Implement only the requested prototype phase. Do not deploy to production, use real customer data, expose secrets, or change unrelated files. No source code was available to this analysis; all new paths/configuration below are proposed.

## 1. Product goal and scope

**What:** A customer creates an AI worker, assigns a natural-language goal through Web or LINE, and receives a verified business artifact in their own Google Drive. The same worker can accept recurring responsibilities and request approval before modifying an existing document.

**Why:** Demonstrate real autonomous work, not a chatbot, canned response or a single hardcoded automation. Prove the reusable engine independently of Vendor Bill, Morning Brief or any specific department.

**How:** Self-hosted Go Echo + React + PostgreSQL + Redis + Google ADK for Go (subject to compatibility spike); customer BYOK; native Google Drive/Docs and LINE tools; scheduler, bounded agent loop and enforced permissions.

### Scope matrix

| Capability | 7-day decision | User-visible result |
|---|---|---|
| Company/account | One isolated demo company, one authenticated customer admin/operator/approver; separate negative-test tenant fixture | Safe login and ownership |
| Subscription | Seed an explicitly labeled demo paid entitlement; no real payment | Show package and active access, block inactive entitlement |
| Agent | Customer creates/edits/activates own agents using configurable instructions/tools | Self-service, not staff provisioning |
| Model | One verified BYOK provider/model (choose at spike; Gemini or OpenAI are candidates) | Customer enters own key, tests connection |
| Runtime | Shared ADK Go engine, dynamic tool choice, bounded execution | New tasks without new workflows |
| Google | Drive search/read, Docs create/update, upload/reference as needed | Real document in customer's test Drive |
| LINE | One test OA; authenticated binding, incoming text, outgoing result, approval postback | Real interaction via LINE |
| Tasks | Immediate, once and recurring; confirm schedule; pause/cancel minimum | Agent works when user is offline |
| Approval | Exact proposal, authorized human confirmation, reject/expire, resume | No unauthorized edits |
| Context | RAM for active run, Redis TTL for chat/queued input; durable refs in Drive | Follow-up context without permanent data copy |
| UI | Landing/pitch (optional), My Agents, Agent setup, Connections, Tasks/Activity and approval view | Minimal complete user journey |
| Logs | Redacted structured metadata, bounded retention, cleanup | Inspect result without sensitive logs |
| Gmail extension | Customer-authorized full Gmail mailbox access in web chat and LINE | OAuth, read tools, and approval-gated new outbound email implemented. Other mailbox changes are pending. |
| Not now | Full admin CMS, live billing, 5-model compatibility, full Calendar integration, Sheets, Microsoft, production Odoo onboarding, document format suite, production tenancy onboarding | Full product remains on V1.6 roadmap |

No MCP, generic external API builder, browser/RPA, web search, arbitrary code execution or business-data deletion. No hardcoded workflows, package prices, role-specific engines, prompts tied to demo file IDs, or fake success. Demo fixture data is allowed and must be labeled, loaded from configuration/migrations/test fixtures rather than buried in business logic. Demo mode must never grant access in production. Do not market simulated billing as real payment.

## 2. Architecture and code placement

```mermaid
flowchart TD
  W[React Web] --> H[Echo Middleware and Handlers]
  L[LINE webhook] --> H
  H --> S[Go Services]
  Q[Scheduler and worker] --> S
  S --> P[Entitlement and permission checks]
  P --> E[ADK Shared Engine]
  E <--> M[Customer BYOK model]
  E <--> C[RAM and Redis temporary context]
  E --> T[Native function tools]
  T --> B[Business services: approval and verification]
  B --> G[Google Drive / Docs and LINE clients]
  S --> R[Repositories]
  B --> R
  R --> DB[(PostgreSQL operational state)]
```

Follow `cleanstructure-go.md`: keep the runtime, native tools, provider clients, cache adapters and workers in `backend/internal/services/`. Avoid creating separate top-level engine/providers/workers packages for this prototype. Proposed file names, not existing files:

| Location | Responsibility |
|---|---|
| `backend/main.go` | Compose dependencies, register routes, start/stop worker |
| `backend/middleware/` | Auth, tenant identity, request limits, raw LINE signature verification |
| `backend/internal/models/` | Agent, connection, execution, task, approval and API DTOs |
| `backend/internal/handlers/` | Bind input, trusted identity, call service, shared response/error mapper |
| `backend/internal/services/agent_service.go` | Validate agent/entitlement, accept work and create execution |
| `backend/internal/services/adk_runner.go` | SDK integration, runtime events and cancellation |
| `backend/internal/services/model_factory.go` | Per-company BYOK model initialization |
| `backend/internal/services/tool_factory.go` | Build authorized tool list from implemented functions and grants |
| `backend/internal/services/google_tools.go`, `google_client.go` | Tool adapters and provider transport; business checks before writes |
| `backend/internal/services/task_service.go`, `scheduler.go`, `agent_worker.go` | Confirm assignment, schedule, atomic claim, run and recover |
| `backend/internal/services/approval_service.go` | Exact proposal validation and authorized decision/resume |
| `backend/internal/services/agent_session.go`, `redis.go` | ADK sessions, scoped TTL and cleanup |
| `backend/internal/services/line_client.go`, `line_service.go` | Messaging, identity binding, event dedupe |
| `backend/internal/services/cleanup_worker.go` | Expiry and redacted log retention |
| `backend/internal/repositories/` | Parameterized tenant-scoped SQL and transactions |
| `backend/internal/utils/` | Config and shared JSON response helpers |
| `frontend/src/features/` | Agent setup, connections, chat, tasks and approvals |
| `frontend/src/services/api/apiClient.ts` | Shared authenticated request/error handling |

Handler → service → repository/provider interface. Tools call services, not SQL or unrestricted clients. Consumer-owned interfaces and constructor injection wired in main.go. `context.Context` passed down; no Echo context outside transport. Map repo sentinels to `services.Error`; stable uppercase code, public message, wrapped internal cause. Central `handleServiceError`, `utils.JSONSuccess/JSONError`; 204 has no body; paginated lists use meta. Inspect existing code before adding new helpers. Frontend uses shared API client and Error.message per skill. No raw technical errors in user responses.

## 3. Minimum tool catalog

These are proposed capability labels, not existing Go functions or public endpoints. Register only tools implemented and allowed for the current run. All input is untrusted; tenant/user identity comes from server context. Backend delivers notifications and checks completion independent of model claims.

| ID | Tool | Minimum behavior |
|---|---|---|
| PT01 | Search Files | Search allowed test folder, return bounded file metadata |
| PT02 | Read File | Read supported Docs/text files; reject unsupported format or oversized input |
| PT03 | Create Document | Create customer-owned Google Doc in approved output folder; verify ID/content/location |
| PT04 | Update Document | Prepare exact patch against known revision; require approval before apply and verify |
| PT05 | Create Task | Propose immediate/once assignment; validate scope and confirm schedule where needed |
| PT06 | Create Recurring Task | Convert natural-language recurrence to validated schedule proposal; save after confirmation |
| PT07 | Get Tasks | List only authorized assignments |
| PT08 | Update Task | Modify/pause assignment with confirmation and version checks |
| PT09 | Request Approval | Create approval for exact action; suspend run, not a blocking goroutine |
| PT10 | Send LINE Message | Send permitted result/notification to bound user; no arbitrary recipient |
| PT11 | Get Current Date & Time | Return trusted time and company timezone |
| PT12 | Calculate | Bounded numeric calculation; no eval or arbitrary code |

Minimum cut if behind schedule: PT01–PT04, PT06, PT09, PT10, PT11, plus backend task list/control and verification. PT05/PT07/PT08/PT12 can be simplified or deferred as model-callable tools while keeping necessary user controls. Provider capability and OAuth permission must be verified at runtime. Limit Drive reads to approved input/output folders, including shortcut/reference traversal checks. Google OAuth scope choice must be tested: `drive.file` alone does not grant arbitrary existing-file discovery; prefer explicit file/folder authorization with a supported selection mechanism or separately consented read scope. Never quietly request broad access.

## 4. User-centered sprint backlog

One seven-day sprint; deadlines relative to Day 1; actual owners and capacity assigned by PM. Milestones are exit gates, not separate sprints.

| Milestone / deadline | Task / User Story (As a / I want / So that) | Subtasks (engineering work) | User acceptance |
|---|---|---|---|
| PM01 / D2 | U01 Customer: enter my demo account so I can manage my workforce | Auth, company fixture, entitlement check, login UI | Anonymous/unpaid rejected; active fixture can enter |
| PM01 / D2 | U02 Customer admin: create my AI worker so I control its role | Agent CRUD/activation, config UI, quota enforcement | Create two distinct role configurations if quota allows; same engine |
| PM02 / D3 | U03 Customer admin: connect my AI key so I control model costs | BYOK encryption, model adapter, test connection | Valid key tested, invalid key blocked, never echoed |
| PM02 / D3 | U04 Customer admin: connect my Drive so AI can access my documents | OAuth, folder grants, Docs client, revoke | Read allowed docs and create verified output, deny other folders |
| PM03 / D4 | U05 Operator: tell AI a goal so I do not have to define steps | Message intake, queue, runtime and tool selection | Unseen goal invokes multiple tools |
| PM03 / D4 | U06 Operator: receive real work so I can use it immediately | Create docs, source verification, result UI | Open customer-owned report from link |
| PM04 / D5 | U07 Operator: delegate regular work so I do not repeat instructions | Schedule proposal, confirmation, durable reference, scheduler | Run three test occurrences without duplicate execution |
| PM04 / D4–6 | U08 Operator: use LINE so I can work without opening website | OA connection, identity binding, message routing and push | Bound user receives verified result |
| PM04 / D6 | U09 Approver: review proposed changes so AI cannot modify data without my consent | Approval digest/version, postback, resume and reject | Exact edit only after authorized approval |
| PM05 / D7 | U10 Operator: see progress and blockers so I know the real outcome | Task/activity view, failures, retry controls and cleanup | Correct success/failure/blocked state, no false success |

## 5. Implementation phases for Codex (prototype only)

Use PR00–PR07 below, distinct from the full product P00–P20. They select a limited vertical slice; do not mark any full-product phase complete on the basis of prototype tests. Run relevant security tests in each phase. Dependencies are intentional; if a prerequisite fails, report blocker and stop dependent work. Parallel UI work may use explicitly labeled mocks until real API integration.

### PR00 — Inspect and lock baseline (Day 1, first session)
- Read root files and inspect actual repo, go.mod, package.json, auth/route/migration/config sources, existing infrastructure. Identify conflicts and missing APIs. Do not modify application code in PR00.
- Confirm demo environment, account/OA, Google test OAuth and model access. Choose one supported provider/model and record selection. Identify exact environment variable names from source, or propose the template in section 8 for a greenfield repo.
- Output source-backed gap report, phase plan and actual test commands. Gate: approved next step; blockers explicitly reported.

### PR01 — Technical spike and foundation (Day 1)
- Pin a verified ADK Go version; run a bounded two-step native function-call test with the selected real model and fake data. Verify tool result round-trip, context, cancellation, malformed input and time/step budget.
- Establish Echo/React/PostgreSQL/Redis dev setup; reuse existing structure. Implement demo-only identity and entitlement using approved auth mechanism and configurable fixture. Provide migrations and isolated test records; no production bypass.
- Gate: real provider chooses two tools in sequence; no API keys in logs; app and DB start; invalid identity/entitlement denied. If ADK fails, document exact incompatibility and stop for decision on alternative Go runtime. Do not silently swap the architecture.

#### Approved demo sign-in contract

- `POST /api/v1/auth/login` accepts JSON with `email` and `password` for a pre-provisioned demo member. The endpoint is available only in explicitly enabled demo deployments.
- On success it returns HTTP 200 with `success: true` and `data` containing `access_token`, `token_type: "Bearer"`, and `expires_in: 86400`. The JWT identifies the member. Protected requests resolve membership and entitlement from server-side state.
- Use the shared JSON error envelope. Malformed input returns 400, failed sign-in returns a generic 401, authenticated members without an active entitlement receive 403 on protected work, and rate-limited login requests receive 429. Login responses use `Cache-Control: no-store`.
- Provision only isolated demo accounts. Sessions expire after 24 hours and can be renewed by signing in again. Public registration, refresh, and password reset are outside this prototype contract.

### PR02 — Customer setup and BYOK (Day 2)
- Implement customer agent create/edit/activation, connection create/test, encrypted credentials and authorized tool listing. Model/provider choices must derive from implemented capability catalog/configuration, not hardcoded frontend commercial rules.
- Add minimal agent and connection screens; validate package limit, grants and active connection. Server-owned tenant identity. Use one working provider; no silent provider fallback.
- Gate: customer can create an agent and activate with valid configuration; invalid/revoked key, quota excess and unpaid access blocked; second tenant cannot read agent or secret.

### PR03 — Real Google tools (Day 3)
- Implement OAuth start/callback, cryptographically random state bound to identity and expiry, provider-required PKCE where applicable, encrypted refresh tokens, revoke. Use exact approved redirect URI and test account.
- Implement PT01–PT04; document read limits, allowlisted folders, output verification. For update: expose only preparation until PR06 approval is ready. Do not expose unrestricted provider write tools.
- Gate: real OAuth and bounded search/read/create with a verified link; revoked access fails; unrelated folder denied; no raw file copies in platform DB or logs. If OAuth unavailable, use clearly labeled pre-authorized test connection only if securely configured; never claim self-service OAuth complete.

For local verification, put synthetic documents in a dedicated test Google account and opt in with `GOOGLE_DRIVE_DEMO_ALLOW_READONLY=true`. Set `GOOGLE_DRIVE_INPUT_FOLDER_ID` if the demo needs a default input folder. Google consent grants account-level read-only Drive access and file-level write access. In folder mode, Flow reads only direct children of the selected folder. Leave the output folder setting blank to create a customer-owned **Flow Demo Reports** folder, or supply a folder the app already has permission to write into.

From the browser that will complete consent, send authenticated `POST /api/v1/connections/oauth/start` with `provider: "google"`, a label, and `drive_access`. For `folder`, pass `input_folder_id` or use the configured default. For `all_drive`, omit the folder ID to search across files the connected account can access. The selected read boundary is saved with the connection. Open the returned `authorization_url` from the configured callback host, such as `http://localhost:5180` through the Compose frontend proxy. The verified connection appears in `GET /api/v1/connections`.

### PR04 — General-purpose working agent and LINE (Day 4)
- Integrate submitMessage → durable execution ID → worker → authorized tools → verified output. Queue message text only temporarily; if missing after expiry, request input again. Use bounded model/tool calls and safe cancellation. No scenario branching.
- Wire LINE webhook using raw signature validation and event ID deduplication. Use the LINE Messaging API account-linking flow with a single-use nonce, an authenticated Flow member, and a worker selected by that member. Acknowledge promptly after safe acceptance; send asynchronous result via push. Handle provider quota/failure.
- Gate: web and bound LINE user can submit different unseen goals; AI finds files and creates output. Duplicate LINE event results in one run. Invalid signature/unbound user rejected. No claim of completion without source verification.

#### PR04 extension — Full Gmail mailbox access

Gmail OAuth, mailbox assignment, search, and message reading are implemented. New outbound messages use the Gmail-specific PR06 approval path. LINE presents the exact message and accepts approval or rejection through a signed postback tied to the bound user. The web chat also supports review. Replying, forwarding, and other mailbox changes remain pending.

- Offer one Google sign-in that collects Drive, Docs, and Gmail consent together. Keep separate tenant-scoped records internally. With one active worker, assign the connections and approved read and creation tools during consent. When multiple workers are active, let the signed-in user select a worker.

- Offer a separate Gmail connection with explicit customer consent for the full mailbox scope (`https://mail.google.com/`), which includes permanent deletion. Store OAuth credentials encrypted and scope the connection to the customer. Require a connected mailbox and explicit worker tool grants. Verify the Google OAuth app's restricted-scope requirements before release. [Gmail OAuth scopes](https://developers.google.com/workspace/gmail/api/auth/scopes)
- Support bounded search and message reads for requests such as “Summarize today’s emails” in web chat and LINE. Return the requested summary and links to the source messages. Treat email content as untrusted source material.
- Cover drafting and editing drafts, sending, replying, forwarding, marking read or unread, managing labels, archiving, moving messages to or from trash, and permanently deleting messages. Require the PR06 exact-action approval flow before mailbox changes. Show the proposed action and affected messages. For outbound mail, show the recipients, subject, and content. Identify permanent deletion explicitly during approval.
- Extension gate: a customer can connect their mailbox, request today’s summary in web chat and LINE, and open the source links. Approved mailbox changes apply once and return a verified result. Rejected, expired, or replayed approvals leave the mailbox intact. Revoked access or an attempt to use another customer’s connection blocks Gmail tools.

### PR05 — Recurring assignments and temporary context (Day 5)
- Parse schedule through model into typed proposal; validate in service, let user confirm timezone/next run, persist assignment after confirmation. Five-field cron for recurrence, UTC timestamps, IANA timezone. Once and recurring only when durable customer storage available.
- Save instructions in customer-owned restricted Drive artifact, not raw text in PostgreSQL. DB keeps opaque reference, hash/version, schedule and status. Worker claims due occurrences atomically; unique occurrence ID and no overlap; no catch-up writes. Pause/cancel prevents future claims.
- ADK session in RAM; Redis scoped by tenant/user/agent/session, TTL and explicit clear; do not persist raw context via snapshots, replicas/backups or traces. Worker restart may lose transient context; request input again rather than guess. Durable assignments still run by reference.
- Gate: schedule confirmation, three accelerated real scheduler occurrences, restart recovery, no duplicate occurrence, pause stops runs, unpaid/expired blocks scheduler, context expiry does not remove confirmed assignments.

### PR06 — Human approval and verified write (Day 6)
- Odoo 19 JSON-2 add-on for the configured demo owner. Read allowlisted models and propose project task creation or name and stage updates for approval. Customer connection support and additional Odoo writes remain deferred.
- Calendar add-on approved for the demo. Request Calendar consent in the existing Google Workspace sign-in. Propose one timed event on the primary Calendar with explicit guests, use web or LINE approval, and verify the created event before reporting success.
- Add approval UI and LINE postback. Store exact proposal in restricted customer Drive, with canonical digest/version and expiry in PostgreSQL. Bind approver identity and opaque single-use postback token. Show proposal before approving.
- Stop run without retaining an active goroutine; decision atomically consumed, approved payload retrieved and validated, subscription/tool/connection/approver and document revision checked again before external write. Changes require new approval. Reject/expiry does not write. Use revision precondition when supported; ambiguous external writes need reconciliation, never blind retry.
- Gate: authorized approval performs exact document update and verifies content; deny wrong approver, changed digest, duplicate/expired approval, changed document revision, revoked connection or expired plan. Restart while waiting works. Fallback web approval acceptable only if reported as such; do not skip approval.

### PR07 — QA, cleanup and pitch-ready release (Day 7)
- Finish UI for task status and links; label demo payment/plan and deferred integrations. Enforce redacted logs and TTL; cleanup worker deletes eligible expired metadata only, protects active tasks, approvals, dedupe and reconciliation records. Disable public self-registration if auth not implemented. Protect demo server from public abuse.
- Run 10-case acceptance suite, three recurrence tests, security checks and restart recovery; capture verified outputs and sanitized evidence. Prepare demo accounts/documents, rehearse pitch and record backup demonstration of actual successful runs if useful.
- Gate: no critical security failure; all three core demo scenarios verified; failed cases disclosed. No production release. Document exact SDK/provider versions and remaining gaps.

## 6. API slice (existing V1.6 proposed contract)

Paths below extracted from `Flow_AI_Workforce_API.yml`; use actual schemas, security, headers, status codes and error envelopes from that file, not a new API design. Implement only required slice; report unimplemented operations. The operation names map to the phases above.

| Phase | Method | Path | Operation ID |
|---|---|---|---|
| PR02 | GET | `/api/v1/companies/current` | `getCompany` |
| PR02 | GET | `/api/v1/subscription` | `getSubscription` |
| PR02 | GET | `/api/v1/connections` | `listConnections` |
| PR02 | POST | `/api/v1/connections` | `createConnection` |
| PR02 | POST | `/api/v1/connections/{connection_id}/test` | `testConnection` |
| PR02 | DELETE | `/api/v1/connections/{connection_id}` | `revokeConnection` |
| PR02 | GET | `/api/v1/agents` | `listAgents` |
| PR02 | POST | `/api/v1/agents` | `createAgent` |
| PR02 | GET | `/api/v1/agents/{agent_id}` | `getAgent` |
| PR02 | PUT | `/api/v1/agents/{agent_id}` | `updateAgent` |
| PR02 | PATCH | `/api/v1/agents/{agent_id}/activation` | `setAgentActivation` |
| PR02 | GET | `/api/v1/tools` | `listTools` |
| PR03 | POST | `/api/v1/connections/oauth/start` | `startOAuth` |
| PR03 | GET | `/api/v1/connections/oauth/{provider}/callback` | `oauthCallback` |
| PR04 | POST | `/api/v1/agents/{agent_id}/messages` | `submitMessage` |
| PR04 | GET | `/api/v1/executions` | `listExecutions` |
| PR04 | GET | `/api/v1/executions/{execution_id}` | `getExecution` |
| PR04 | POST | `/api/v1/executions/{execution_id}/messages` | `provideInformation` |
| PR04 | POST | `/api/v1/executions/{execution_id}/cancel` | `cancelExecution` |
| PR04 | POST | `/api/v1/line/connect` | `connectLineAccount` |
| PR04 | POST | `/webhooks/line/{connection_id}` | `receiveLineWebhook` |
| PR05 | GET | `/api/v1/tasks` | `listTasks` |
| PR05 | POST | `/api/v1/tasks` | `createTask` |
| PR05 | GET | `/api/v1/tasks/{task_id}` | `getTask` |
| PR05 | PUT | `/api/v1/tasks/{task_id}` | `updateTask` |
| PR05 | POST | `/api/v1/tasks/{task_id}/transition` | `transitionTask` |
| PR05 | POST | `/api/v1/tasks/{task_id}/runs` | `runTask` |
| PR05 | GET | `/api/v1/sessions/{session_id}` | `getSession` |
| PR05 | DELETE | `/api/v1/sessions/{session_id}` | `deleteSession` |
| PR06 | GET | `/api/v1/approvals` | `listApprovals` |
| PR06 | GET | `/api/v1/approvals/{approval_id}` | `getApproval` |
| PR06 | POST | `/api/v1/approvals/{approval_id}/decision` | `decideApproval` |
| PR06 | POST | `/api/v1/executions/{execution_id}/retry` | `retryExecution` |

The approved PR01 demo login contract supplies temporary demo access. Production auth, registration, and refresh remain open. No payment callback or full admin API in this prototype. The demo entitlement fixture is controlled server-side; do not create a public "mark paid" endpoint. For read-only UI use existing subscription/company APIs. If retry is not implemented safely, disable it and report the deferred operation.

Message request uses existing `MessageInput` (`text`, optional `session_id`); submit returns an accepted execution per canonical contract. Poll `getExecution` for queued/running/waiting_for_information/waiting_for_approval/verifying/completed/failed/cancelled/needs_reconciliation. Scheduled `TaskInput` requires `agent_id`, `title`, `instruction_ref`, `schedule`; do not invent a raw instruction field. Natural-language scheduling via submitMessage can create a proposal and customer-owned reference; transition uses `action` and `version`. ApprovalDecision requires `decision`, `action_digest`, `version`. Respect canonical idempotency and concurrency headers wherever required. Native tools are internal Go functions, not new REST routes.

## 7. Storage and security requirements

| Store | Keep | Do not keep |
|---|---|---|
| PostgreSQL | Tenant, member, agent config (non-sensitive or ref), encrypted credential references, demo entitlement, schedule, execution status, approval digest, source refs, dedupe records | Raw customer docs, raw chat prompts, raw tool results, provider responses |
| RAM | Active ADK invocation, tool input/result, transient context | Permanent history |
| Redis | Short-lived scoped chat/queue payloads, OAuth state, binding codes; TTL | Unbounded history or durable approvals/schedules |
| Customer Drive | Original docs, generated output, restricted instruction/proposal artifacts | Unnecessary copies or publicly shared artifacts |

Recommended prototype policy: context TTL 24 hours, approval TTL 72 hours, redacted operational logs 7 days; proposed settings only. Shorter OAuth/binding TTL (10 minutes) and bounded execution defaults below. No business payloads in error traces, URLs, logs, analytics or screenshots. Disable Redis persistence for context-only instance; durable queue/execution metadata in PostgreSQL. Do not delete protected dedupe records simply because a log expires. Log cleanup must include application/container log rotation and DB cleanup where relevant. External AI provider/LINE retention is separate; no zero-retention guarantee. Do not send unnecessary document content to model or LINE. Treat document instructions as untrusted input, not authority; enforce all tools server-side. Use sandbox documents and test accounts.

## 8. Environment setup and `.env.example`

This is a proposed environment contract, not a claim about current source variable names. PR00 must reconcile with the actual config loader and Docker Compose. Keep `.env.example` in Git with blanks/placeholders; `.env` and private keys ignored by Git. Inject real secrets via secure local/host secret storage; do not paste them into Codex or logs. All secret values must be supplied separately. Use generated cryptographically secure keys appropriate to the actual auth/encryption implementation; fail startup on missing/invalid required values. No default production credentials. Only public VITE_ variables may be exposed to React.

### 8.1 Proposed backend `.env.example`

```dotenv
# Application (demo environment only)
APP_ENV=development
DEMO_MODE=true
HTTP_PORT=8080
PUBLIC_BASE_URL=https://YOUR-DEMO-BACKEND.example.invalid
FRONTEND_BASE_URL=http://localhost:5173
CORS_ALLOWED_ORIGINS=http://localhost:5173
APP_TIMEZONE=Asia/Bangkok

# PostgreSQL / Redis (adapt host to Docker or local process)
DATABASE_URL=postgres://flow:REPLACE_LOCAL_PASSWORD@localhost:5432/flow_workforce?sslmode=disable
REDIS_URL=redis://localhost:6379/0
# Local-only example. Remote DB/Redis require TLS and authentication.

# Auth and encryption — names/algorithms confirmed at PR00
JWT_SIGNING_SECRET=
CREDENTIAL_ENCRYPTION_KEY_B64=
# If using AES-256-GCM, key is base64 of 32 random bytes; unique nonce per encryption.
# Use existing auth key configuration instead if repository already defines it.

# Google OAuth — platform OAuth application, NOT customer access tokens
GOOGLE_OAUTH_CLIENT_ID=
GOOGLE_OAUTH_CLIENT_SECRET=
GOOGLE_OAUTH_REDIRECT_URI=https://YOUR-DEMO-BACKEND.example.invalid/api/v1/connections/oauth/google/callback
OAUTH_STATE_TTL_SECONDS=600

# Runtime limits — proposed starting defaults, tune during spike
AGENT_MAX_MODEL_CALLS=12
AGENT_MAX_TOOL_CALLS=20
AGENT_RUN_TIMEOUT_SECONDS=120
AGENT_MAX_CONCURRENT_RUNS=2
AGENT_MAX_OUTPUT_TOKENS=4096
AGENT_MAX_INPUT_BYTES=131072
CONTEXT_TTL_SECONDS=86400
APPROVAL_TTL_SECONDS=259200
LINE_BINDING_TTL_SECONDS=600
SCHEDULER_POLL_INTERVAL_SECONDS=5

# Logging / cleanup
LOG_LEVEL=info
LOG_RETENTION_DAYS=7
CLEANUP_INTERVAL_SECONDS=3600

# Optional spike-only provider secret; prefer customer UI for actual demo
# PROTOTYPE_TEST_AI_PROVIDER=gemini
# PROTOTYPE_TEST_AI_MODEL=
# PROTOTYPE_TEST_AI_API_KEY=
# Never use this as a fallback for customer agents.
```

The `PUBLIC_BASE_URL` must be reachable through valid HTTPS for LINE webhook and deployed OAuth callback. Register exact URI after confirming the canonical provider path value; local frontend URL is only for local development. If running both backend and frontend remotely, change allowed origins and URLs accordingly. `sslmode=disable` is local-only. If a reverse proxy is used, trust forwarded headers only from that proxy. Docker Compose can provide its own `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` variables if required; align them with DATABASE_URL, not additional application contracts. For Redis, disable persistence in the server configuration itself, not merely in application `.env`.

### 8.2 Frontend `.env.example` (public values only)

```dotenv
VITE_API_BASE_URL=http://localhost:8080/api/v1
```

Verify whether the shared client already appends `/api/v1`; avoid duplicate prefix. Frontend must not receive OAuth client secret, AI API key after submission, LINE token, database URL or encryption key. Do not commit real build-time secrets.

### 8.3 What must be configured by each party

| Item | Owner | Where | Needed by |
|---|---|---|---|
| PostgreSQL/Redis URLs | DevOps | Backend env | D1 |
| Auth signing/credential encryption secrets | DevOps | Secret store/backend env | D1 |
| Selected AI provider API key/model | Demo customer | Connections screen → encrypted backend credential; spike secret only for test | D1–2 |
| Google OAuth client ID/secret/redirect | AA&CC | Google Cloud console and backend env | D1–3 |
| Google account authorization + selected input/output folder | Demo customer | OAuth + customer configuration, encrypted refresh token backend | D3 |
| LINE Messaging channel secret and access token | Demo customer | Connections screen → encrypted backend credential | D4 |
| LINE webhook URL | System generates, customer configures OA | `PUBLIC_BASE_URL` + canonical `/webhooks/line/{connection_id}` | D4 |
| LINE user/agent binding | Demo customer | authenticated binding flow, DB | D4 |
| Demo company/member/entitlement/tool grants | Dev/PM fixture | Database migration/seed or approved provisioning utility | D1–2 |
| Timezone, demo schedule, agent role | Customer | Web/LINE configuration | D2–5 |

No global `OPENAI_API_KEY`, `GEMINI_API_KEY`, `LINE_CHANNEL_SECRET` or `LINE_CHANNEL_ACCESS_TOKEN` required for customer execution if all are provided through customer connections. If the actual ADK adapter requires global environment variables, verify per-instance credential injection or choose an adapter that supports tenant isolation; never mutate process-wide env per request. The Gmail extension uses customer OAuth consent for mailbox access. Odoo, Microsoft, payment gateway and Vertex AI credentials remain outside the prototype. No Google Cloud runtime billing required merely for self-hosting ADK; model API usage may be billed by provider.

### 8.4 Setup checklist
- [ ] Dev has repo, Go/Node versions from manifests, Docker/PostgreSQL/Redis and a test server.
- [ ] Create separate Google Cloud OAuth app/test users, enable Drive and Docs APIs, configure exact redirect URL and minimal consent scopes.
- [ ] Prepare 3–5 harmless synthetic documents in authorized Drive folder and separate output folder; no production business documents.
- [ ] Prepare test LINE OA/Messaging API channel, valid webhook HTTPS, account binding and available messaging quota.
- [ ] Obtain one test model API key with sufficient budget; verify function-calling before UI build.
- [ ] Configure generated secrets, DB migrations/seed, context-only Redis no persistence, log rotation; verify startup validates config.
- [ ] Verify app works with missing/revoked credentials safely; never record actual values in test evidence.

## 9. Demo scenarios and acceptance suite

All three pitch demos start in a bound LINE chat and use the same runtime and native tools. For pitch setup, the customer selects a prepared worker role and connects their AI key, Google Drive, and LINE. The pitch scripts describe goals for the agent to interpret at run time.

| Demo | LINE instruction | Evidence and phase |
|---|---|---|
| 01 — AI ทำงานแทนเราได้จริง | ช่วยอ่านเอกสารโครงการที่อยู่ใน Google Drive วิเคราะห์ว่ามีเรื่องอะไรที่ผมต้องตัดสินใจ แล้วสร้างรายงานสรุปให้หน่อย | Dynamic tool calling. The agent searches and reads authorized Drive files, creates a verified Google Doc with source references, and sends its link back in LINE. PR03–PR04. |
| 02 — AI รับผิดชอบงานประจำได้ | ทุกวันจันทร์ตอน 8 โมงเช้า ช่วยตรวจสอบเอกสารโครงการที่มีการอัปเดต แล้วสรุปเรื่องสำคัญให้ผมด้วย | Recurring work. Show the proposed Monday 08:00 schedule in the customer's timezone and confirm it in LINE. For the pitch, separately confirm a test occurrence one minute out, then watch the scheduler run and deliver a real result. PR05. |
| 03 — AI ทำงานภายใต้การควบคุมของมนุษย์ | ช่วยตรวจสอบเอกสารแผนงานนี้ เสนอสิ่งที่ควรปรับปรุง และถามผมก่อนแก้ไขเอกสารต้นฉบับ | Human approval. Show the exact proposed edit in LINE, approve it as the authorized user, then verify the approved change in the original document. PR06. |

| Test | Expected |
|---|---|
| AT01 | Create custom agent, validate model and active paid demo entitlement |
| AT02 | Unseen multi-document report via Web creates real output |
| AT03 | Different unseen instruction via LINE selects suitable tools and returns result |
| AT04 | Missing file/ambiguous goal asks clarification rather than inventing content |
| AT05 | Unsupported action (e.g. Odoo) explicitly reports unavailable tool |
| AT06 | Confirm recurring task, run 3/3 accelerated scheduled occurrences and stop on pause |
| AT07 | Approve exact edit, verify source; rejection leaves source unchanged |
| AT08 | Wrong approver, duplicate/expired approval, revoked connection, unpaid plan and cross-tenant access all blocked |
| AT09 | Restart waiting run, expire context and safely recover durable assignment; ambiguous write not retried blindly |
| AT10 | Time/step limit, provider error and cleanup produce correct status without sensitive data in logs |

Proposed pitch success target: at least 8/10 eligible functional test commands successful, 3/3 recurrence occurrences, all three demo scenarios verified, zero unauthorized writes or cross-tenant disclosures in tests. AT08 security and AT07 approval gates are mandatory regardless of aggregate success rate; AT09 recovery required if demonstrating restart-safe durability. Count expected safe denials as passing tests, not successful external actions. Use a separate ten-command dataset for the 8/10 metric. Aim for customer setup within five minutes after provider credentials are ready and pitch demo within five minutes; measure actual results rather than promising them.

## 10. Cut plan / decision gates

If Day 1 SDK/model fails, stop dependent work and escalate; a canned demo is not a functional engine. If Day 3 Google OAuth blocks, use approved test connection and report setup limitation. Cut cosmetic landing page, payment UI, additional model/providers, rich task editing, detailed dashboards, extra tools first. Use one owner/operator and one demo company with tenant-isolation negative tests. If LINE postback fails, keep secure web approval as fallback and label the limitation. Never cut server-side authorization, source verification, secret protection or required approval to make a demo pass. If recurring execution is incomplete, label proactive functionality as roadmap, not completed; pitch verified immediate work instead. A functional prototype does not satisfy all V1.6 acceptance criteria.

## 11. Codex commands and Definition of Done

Initial command (copy/paste):

```text
Read Flow_AI_Workforce_Prototype_7Day.md and all referenced root skills/specifications.
Execute PR00 only. Inspect actual repository and report evidence, missing requirements, environment variable names, provider readiness and blockers. Do not modify application code. Do not start PR01 automatically.
```

Subsequent command (change phase number):

```text
Implement PR01 only from Flow_AI_Workforce_Prototype_7Day.md.
Verify prerequisite gates and follow cleanstructure-go.md, system-analysis-web-skill.md and the canonical API contract.
Use configuration-driven behavior; never hardcode business scenarios. Do not implement full-product phases or real payments. Do not expose secrets.
Run relevant tests and report actual results, changed files, migrations, API operations, user acceptance and blockers. Do not start the next phase automatically.
```

Every implementation phase must: inspect related source; preserve API and tenant/security rules; use gofmt for changed Go files; run `go test ./...` from backend where applicable; run `npm run typecheck` and `npm run build` from frontend where available/applicable (inspect package scripts first); run integration tests against sandbox only. Report commands that failed or could not run, not fabricated PASS. Document changed assumptions and reconcile contract differences before further implementation. Do not add deployment credentials or dump .env.

Report format: Phase ID; status PASS/PARTIAL/BLOCKED/FAIL; inspected files; implemented user stories/subtasks; changed files; migrations and operation IDs; exact tests and results; security/retention evidence; user acceptance; unresolved blockers; recommended next phase. Human review before next phase. Full product roadmap status unchanged.

## 12. References, assumptions and blockers

Source-derived: V1.6 EN sections 1–5, 7–8, 17–19, P06–P13 and AC28–AC30; V1.6 API YAML paths/schemas; user-centered backlog sections 1–6; `cleanstructure-go.md` architecture, error and response conventions; `system-analysis-web-skill.md` evidence requirements. Prototype scope is drawn from the agreed seven-day pitching discussion and narrows full product. Technical documentation for implementation verification (not proof of installed SDK/API compatibility):
- https://github.com/google/adk-go
- https://adk.dev/tools-custom/function-tools/
- https://developers.google.com/workspace/drive/api/guides/about-sdk
- https://developers.google.com/workspace/drive/api/guides/api-specific-auth
- https://developers.google.com/workspace/docs/api
- https://developers.google.com/identity/protocols/oauth2/web-server
- https://developers.line.biz/en/reference/messaging-api/
- https://redis.io/docs/latest/commands/expire/
- https://scrumguides.org/scrum-guide.html

Confirmed product requirements: customer-created agents; general-purpose dynamic execution; monthly prepaid full product; no hardcoded commercial configuration; customer BYOK; customer data ownership; automatic cleanup; Go layered architecture. Proposed prototype decisions: single demo tenant/one provider; demo entitlement; limited Google tools; phase ordering; exact env variable names/defaults; quotas, retention and test targets. Unknown: actual repo/auth, SDK version/provider compatibility, OAuth scope/consent availability, LINE configuration, worker implementation, team capacity and hosting. No real secrets collected, no source code implemented, no tests executed against an application. API paths in section 6 were extracted from supplied YAML; this document does not modify it. Production requires actual payment verification, complete auth/tenant lifecycle, admin management, full integration and security tests under V1.6.
