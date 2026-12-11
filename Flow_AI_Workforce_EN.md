# System Analysis: Flow AI Workforce — implementation baseline
Version 1.6 / 8 December 2026 / Proposed API contract, not implemented

## V1.6 — Authoritative clarification and implementation gates

**Confirmed:** General-purpose, goal-driven business AI worker; customer-created agents; monthly prepaid subscription; dynamic commercial configuration; Super Admin platform management; automatic log cleanup. Vendor Bill and Morning Brief are examples only. The engine must not contain scenario-specific branching. Native tools remain bounded by implemented integrations, policy and approval.

**API guide:** `Flow_AI_Workforce_API.yml` is the single canonical OpenAPI contract (64 proposed operations: 24 admin, 40 customer/system). Use `submitMessage` for natural-language goals, `getExecution` for status, `provideInformation` for clarification, `createTask` for scheduled assignments and `decideApproval` for human decisions. Admin routes are under `/api/v1/admin/`.

**Open implementation gates:** P02 must inspect/approve registration, login and token lifecycle before adding routes. P04 must approve payment provider, callback authentication and independent verification before live payment; a client claim never activates access. P09–P11 must establish a customer-controlled durable reference store: transient immediate messages in RAM/Redis; scheduled instructions and exact pending proposals stored in authorized customer storage with opaque references/digests in PostgreSQL. If durable storage is unavailable, reject or request configuration before accepting durable work; never silently persist raw business data. Expired transient input must be requested again, not invented. These are proposed safeguards, not verified implementations. No new auth/payment webhook paths are finalized without source/provider evidence.

## 1. Executive summary
Build a task-centric AI workforce for SMEs: assign responsibilities by LINE or web, read customer systems, recommend, prepare, execute authorized work, verify and follow up. Latest conversation supersedes original Master Summary §1 and §3 on Workspace, Odoo/Python platform core and read-only MVP. Confirmed direction: company-centric, multi-agent, one LINE OA/company, BYOK, Go Echo/React/PostgreSQL/Redis, no permanent business-data copies. Proposed: self-hosted ADK Go, specific routes, roles, schemas and controls below. Unknown: actual source, existing auth, deployed integrations and SDK compatibility. No existing endpoints verified or modified. cleanstructure-go.md describes Stock Linebot, not proof of Flow implementation.

## 2. Scope
Paid subscription, dynamic package entitlements, platform administration and automatic retention cleanup are mandatory MVP requirements. The extension in section 17 supersedes any inconsistent access or retention assumptions above/below.
Native integrations: AI providers (Gemini/OpenAI/Claude/DeepSeek/Qwen subject to tests), LINE, Google Drive/Docs/Sheets/Calendar/Gmail, Microsoft OneDrive/Excel/Outlook, Odoo Project/CRM/Sales/Accounting plus proposed Inventory/Purchase/HR. Document generation (DOCX/XLSX/PPTX/PDF/CSV/Markdown/chart). Immediate, once and recurring tasks; conditional polling deferred until trigger requirements approved. No Workspace, MCP, generic API builder, web search, browser/RPA, arbitrary code execution, multi-agent collaboration, vector DB, accounting posting/payment or business-data deletion. 112 capabilities previously discussed are a candidate catalog, not 112 public routes or mandatory release items.

## 3. Actors and permissions (proposed)
| Actor | View | Create/update | Approve | Admin/export/delete |
|---|---|---|---|---|
| Company admin | tenant configuration and permitted records | agents, grants, connections, members | only if designated | revoke connections; redacted audit; no business deletion |
| Operator | assigned agents/tasks/runs | messages, assignments, permitted changes | only if designated | clear own temporary session |
| Approver | assigned proposal and relevant run | decision only | exact assigned action | none |
| Viewer | permitted metadata | none | none | none |
| Agent/worker | scoped tools and execution state | authorized tool actions | never | none |
Roles are capability grants, not hierarchy; admin does not bypass business approval. All lookups include tenant and object-level grants. Cross-tenant lookup returns 404; insufficient action privilege 403. Authentication mechanism proposed JWT for existing membership; onboarding/invitation/login/refresh contract depends on actual auth source, not assumed from Stock Linebot. LINE identity linked by short-lived single-use code issued to authenticated member; signature is not user authorization.

## 4. Functional requirements
| ID | Requirement |
|---|---|
| FR-01 | Authorized Customer Admin independently creates, configures, activates and manages company agents within an active verified paid subscription. Validate package quotas, model capabilities, authorized tools and connections; activation fails if checks fail. AA&CC Platform Admin cannot create or configure customer agents. |
| FR-02 | Operator submits a message via web or bound LINE identity; backend queues an execution and returns status without blocking on AI. |
| FR-03 | Agent proposes immediate/once/recurring assignment; user confirms scope before scheduling. |
| FR-04 | Scheduler claims due occurrences atomically, creates one run per occurrence and advances schedule. |
| FR-05 | Engine exposes only authorized native tools and bounds model/tool calls; each tool invokes business service. |
| FR-06 | Sensitive action waits for designated human approval of immutable proposal; approved execution resumes independently of chat session. |
| FR-07 | Agent interprets a general business goal, dynamically selects authorized tools, executes multi-step work, requests missing information or approval, verifies results and reports completion or blockers. No predefined use-case workflow is required. |
| FR-08 | System reports progress/outcome via LINE/web, supports information requests, safe retries and cancellation. |
| FR-09 | Customer Admin connects/revokes provider credentials; secrets never returned; revocation stops subsequent access. |
| FR-10 | Agent creates documents in customer storage, keeps transient context only and exposes authorized result references. |
| FR-11 | System records redacted business audit events and measures task success, cost, latency and correction rate. |

## 5. Business rules
BR-01 tenant derived from trusted identity, never model arguments. BR-02 enforce permission at every tool call and before resume. BR-03 write approvals bind tenant, user, execution, exact canonical payload digest, expiry and action version; atomic single-use decision; changed payload requires new approval. BR-04 accounting draft only; validate vendor, company, currency, account, tax, period, amount; no assumption variable expenses equal last month. BR-05 deduplicate LINE event IDs, HTTP idempotency keys and task occurrence keys; same key/different payload => 409. External write cannot be guaranteed exactly-once without provider support; ambiguous write enters reconciliation, no blind retry. BR-06 timezone IANA, timestamps UTC RFC3339; proposed cron five fields, reject unsupported schedules; once requires run_at, recurring requires cron, immediate neither. Proposed missed-run policy: no automatic catch-up of financial writes; notify operator; no overlapping occurrence per task. BR-07 paused/cancelled task stops new runs; cancellation cannot undo external side effects. BR-08 approval expiry proposed 72 hours, temporary session TTL proposed 24h; expiry checked server-side. BR-09 connection revocation/permission changes invalidate future tool execution including approved actions. BR-10 model output is untrusted, verify schema and source records; no provider fallback without consent. BR-11 limits on steps, tokens, time, concurrent jobs and retries configurable; fail closed. BR-12 no raw prompts, business documents, provider responses or secrets in logs or durable platform database; user-configured instructions may contain business data and must be minimized or stored in customer-controlled storage. BR-13 updates use optimistic concurrency; If-Match carries quoted integer version, mismatch 409; missing precondition 400. BR-14 proposed action reference and digest must be accessible only to assigned approver; retrieve exact version and verify digest before execution. BR-15 LINE approval postback carries opaque nonce, mapped to bound user and action server-side; never trust postback alone.

## 6. Workflows
### Illustrative use case only: assignment and monthly expense
Trigger: bound user requests recurring fixed costs via LINE. Preconditions: active finance agent, Odoo connection, designated approver, customer-controlled proposal storage. Agent reads prior bills, asks user to confirm exact recurring items and schedule; saves instruction reference and schedule. On due date worker reads approved template and current data, validates and checks duplicates; writes immutable proposal into customer storage; creates approval metadata and notifies LINE. On approval, backend reloads and verifies exact proposal, rechecks permission and accounting configuration, creates draft bills, verifies each record, reports links. Rejection/expiry skips occurrence; recurring assignment remains active. Missing values => waiting_for_information; changed inputs require new proposal; partial success => record per-item result, reconcile before retry. No financial data is invented. Vendor Bill is a candidate model, not confirmation of Wine O’Clock accounting setup.

```mermaid
flowchart TD
 A[LINE or web assignment] --> B[Validate and confirm task]
 B --> C[Scheduler queues occurrence]
 C --> D[Agent reads sources]
 D --> E[Prepare immutable proposal]
 E --> F[Approval pending]
 F -->|Approved| G[Recheck authorization and digest]
 F -->|Rejected or expired| H[Cancel occurrence]
 G --> I[Create draft and verify]
 I --> J[Notify result]
 I -->|Ambiguous result| K[Reconcile before retry]
```
Task transitions: pending_confirmation -> active; active -> paused/cancelled; paused -> active/cancelled; material edits -> pending_confirmation. Cancelled terminal. Execution: queued -> running -> waiting_for_information/waiting_for_approval/verifying/failed/cancelled/needs_reconciliation; information or approved action -> queued; verifying -> completed/failed/needs_reconciliation. Rejection/expiry -> cancelled. Failed -> queued only eligible retry. Reconciliation -> verifying or failed after evidence. Completed terminal. Approval: pending -> approved/rejected/expired; approved -> consumed when durable action claim is created (retry uses same claim, never new approval replay). Separate task, execution and per-action state.

## 7. Proposed data model and code layout
No existing schema inspected. UUID PKs; tenant_id NOT NULL on tenant entities; composite tenant-scoped foreign keys; timestamps UTC. Proposed tables:
| Entity | Fields / constraints / retention |
|---|---|
| companies | id, name, timezone; one tenant per company |
| memberships | tenant_id, user_id, role, active; unique tenant/user; existing auth integration TBD |
| agents | tenant_id, id, name, instruction reference or non-sensitive instruction, model_connection_id, model, active, version |
| connections | tenant_id, id, provider, label, encrypted credential or vault reference, status; unique active LINE connection per tenant |
| agent_tools / agent_connections | tenant_id, agent_id, tool_id or connection_id; unique pairs; capability and object grants |
| line_bindings | tenant_id, connection_id, member_id, LINE user identifier; unique connection/user; revoke on membership removal |
| tasks | tenant_id, id, agent_id, title, instruction_ref, schedule_kind, cron/run_at, timezone, next_run_at, status, version; index status/next_run_at |
| executions | tenant_id, id, task_id nullable, agent_id, occurrence_key, status, result_ref, error_code, timestamps; unique task/occurrence; queue index |
| approvals | tenant_id, id, execution_id, designated_approver, proposal_ref, digest, version, expiry, status; unique action/version |
| action_claims | tenant_id, execution_id, action_key, payload_digest, status, external_record_ref; unique action key; per-item reconciliation |
| idempotency / inbox / outbox | tenant_id, scope, key, request digest, result reference, expiry; unique scope/key; transactional queue/outbox |
| audit_events | tenant_id, actor, action, target, timestamp, outcome, redacted metadata; append-only |

RAM: ADK active invocation. Redis: scoped temporary session, proposed TTL 24h, explicit deletion, no persistence/backups for context instance, bounded size; custom adapter subject to SDK validation. PostgreSQL: durable operational metadata, no raw business payload. Durable message/proposal payloads live in customer-controlled storage; queue holds references only. If no authorized customer store is configured, reject durable business assignments rather than silently persist payload; immediate requests can be offered as non-recoverable execution only after separate design approval. Source access and AI-provider retention are separate privacy risks. Encrypted credential storage keys outside DB. New migrations additive, no known backfill; test rollback on clean environment, never drop live records without reviewed backup/export. Retention of operational metadata and audit TBD.

Code layout follows `cleanstructure-go.md`: pragmatic layered Clean Architecture, not a new architecture migration. All proposed runtime adapters, provider clients, cache adapters and workers live in `internal/services/`; no sibling engine/tools/providers/workers packages are required. File names below are proposed, not observed.

```text
backend/
  main.go
  middleware/                 # auth, tenant, rate limits, LINE signature
  internal/
    models/                   # domain structures and API DTOs
    handlers/                 # agent, task, execution, approval, connection, LINE
      auth_handler.go         # shared handleServiceError convention
    services/
      errors.go
      agent_service.go
      agent_engine.go         # internal runtime interface
      adk_runner.go
      agent_factory.go
      model_factory.go
      tool_factory.go
      agent_context.go
      agent_session.go
      task_service.go
      execution_service.go
      approval_service.go
      permission_service.go
      accounting_service.go
      connection_service.go
      odoo_tools.go           # ADK function wrappers; call business services
      google_tools.go
      microsoft_tools.go
      internal_tools.go
      odoo_client.go
      google_client.go
      microsoft_client.go
      line_client.go
      redis.go
      scheduler.go
      agent_worker.go
      followup_worker.go
    repositories/             # SQL, transactions, sentinel errors
    utils/                    # configuration and JSON helpers
frontend/src/
  features/                   # feature pages, hooks, services, types
  services/api/apiClient.ts
  types/api.ts
```

Dependencies: HTTP -> middleware -> handlers -> services -> consumer-owned store/provider/cache interfaces -> adapters. Workers invoke services directly; native tools invoke business services before provider calls. ADK handles runtime, not authorization. Repositories contain SQL and ownership predicates; services contain validation and transitions. Pass context.Context from the request; no Echo contexts in services or repositories. Constructor injection in main.go wires adapters, registers routes, starts workers and shuts down. No separate Tool Registry server. Frontend uses component -> hook/feature service -> shared API client. Authentication integration remains pending source inspection.

## 8. API impact
Existing verified endpoints: none. Modified endpoints: none. All below **Proposed**, not observed. OpenAPI companion is normative draft for DTOs and method/path. Role labels are proposed capability bundles. All tenant API paths derive company from verified active membership; list responses paginate page=1 limit=20 max=100; filter design deferred. All user input validated server-side; write-only secrets never serialized. POST with Idempotency-Key requires same caller/tenant/operation and request digest; retry returns original result. HTTP 202 means accepted, not completed; UI polls execution resource. No public generic tool invocation endpoint. OAuth callback validates state/PKCE where supported, fixed redirect and provider; never accept arbitrary callback URL. Odoo URL restricted to approved endpoints and protected against SSRF, redirects and DNS rebinding.

| Method | Proposed path | Role | Body schema | Success | Purpose / side effect |
|---|---|---|---|---|---|
| GET | `/api/v1/companies/current` | member | — | 200 Company | Read active company from authenticated membership. |
| GET | `/api/v1/members` | customer_admin | — | 200 Member[] | List memberships for current company. |
| PATCH | `/api/v1/members/{member_id}` | customer_admin | MemberUpdate | 200 Member | Change role or active status; prevent removal of last admin. |
| GET | `/api/v1/agents` | member | — | 200 Agent[] | List agents visible to caller. |
| POST | `/api/v1/agents` | customer_admin | AgentInput | 201 Agent | Create inactive agent; validate connection ownership and tool grants. |
| GET | `/api/v1/agents/{agent_id}` | member | — | 200 Agent | Read authorized agent. |
| PUT | `/api/v1/agents/{agent_id}` | customer_admin | AgentInput | 200 Agent | Replace configuration; use If-Match version; revalidate grants. |
| PATCH | `/api/v1/agents/{agent_id}/activation` | customer_admin | Activation | 200 Agent | Enable only after successful connection and capability checks; use If-Match. |
| GET | `/api/v1/tools` | member | — | 200 Tool[] | List native capabilities available to caller and tenant; no arbitrary API invocation. |
| GET | `/api/v1/connections` | customer_admin | — | 200 Connection[] | List redacted provider connection metadata. |
| POST | `/api/v1/connections` | customer_admin | ConnectionInput | 201 Connection | Store encrypted provider credentials; one active LINE OA per company. |
| POST | `/api/v1/connections/{connection_id}/test` | customer_admin | — | 200 Connection | Validate credentials and capabilities; bounded provider requests. |
| DELETE | `/api/v1/connections/{connection_id}` | customer_admin | — | 204  | Revoke local use and provider grant where supported; block dependent runs. |
| POST | `/api/v1/connections/oauth/start` | customer_admin | OAuthStart | 200 OAuthURL | Generate short-lived state and authorization URL for fixed provider. |
| GET | `/api/v1/connections/oauth/{provider}/callback` | oauth | — | 303  | Validate state, user, tenant and provider; exchange code; redirect to allowlisted UI. |
| POST | `/api/v1/line/binding-code` | member | — | 201 BindingCode | Create short-lived single-use code to bind authenticated user to LINE identity. |
| POST | `/api/v1/agents/{agent_id}/messages` | operator | MessageInput | 202 Execution | Durably queue user message; persist only customer-controlled input reference and operational metadata. |
| GET | `/api/v1/sessions/{session_id}` | operator | — | 200 Session | Return caller-owned temporary messages if retained; 404 after expiration. |
| DELETE | `/api/v1/sessions/{session_id}` | operator | — | 204  | Clear temporary conversation data; does not cancel durable tasks. |
| GET | `/api/v1/tasks` | member | — | 200 Task[] | List authorized assignments. |
| POST | `/api/v1/tasks` | operator | TaskInput | 201 Task | Create pending-confirmation task; validate customer-controlled instruction reference. |
| GET | `/api/v1/tasks/{task_id}` | member | — | 200 Task | Read authorized assignment. |
| PUT | `/api/v1/tasks/{task_id}` | operator | TaskInput | 200 Task | Replace task configuration using If-Match; reset confirmation for changed scope. |
| POST | `/api/v1/tasks/{task_id}/transition` | operator | TaskTransition | 200 Task | Confirm, pause, resume or cancel assignment with optimistic concurrency. |
| POST | `/api/v1/tasks/{task_id}/runs` | operator | — | 202 Execution | Queue one manual run of active assignment; deduplicate request. |
| GET | `/api/v1/executions` | member | — | 200 Execution[] | List permitted execution metadata. |
| GET | `/api/v1/executions/{execution_id}` | member | — | 200 Execution | Read execution status and authorized result reference. |
| POST | `/api/v1/executions/{execution_id}/cancel` | operator | — | 202 Execution | Request cooperative cancellation; cannot undo completed external actions. |
| POST | `/api/v1/executions/{execution_id}/retry` | operator | — | 202 Execution | Retry eligible failed step only; reconcile ambiguous write first. |
| POST | `/api/v1/executions/{execution_id}/messages` | operator | MessageInput | 202 Execution | Resume waiting-for-information execution with authorized input. |
| GET | `/api/v1/approvals` | approver | — | 200 Approval[] | List approvals assigned to authenticated approver. |
| GET | `/api/v1/approvals/{approval_id}` | approver | — | 200 Approval | Read exact proposal reference and digest. |
| POST | `/api/v1/approvals/{approval_id}/decision` | approver | ApprovalDecision | 200 Approval | Atomically decide once; verify digest/version/expiry; enqueue approved action. |
| GET | `/api/v1/audit-events` | customer_admin | — | 200 AuditEvent[] | List redacted business audit events. |
| POST | `/webhooks/line/{connection_id}` | line | — | 200  | Verify signature on raw body; deduplicate events; durably accept before acknowledgment; resolve LINE binding. |

### Response conventions (cleanstructure-go.md)
Success: `{"success":true,"data":{"id":"..."},"message":"Created."}`; paginated: `{"success":true,"data":[],"meta":{"page":1,"limit":20,"total":0}}`. 204 no body; OAuth callback redirect; LINE webhook 200 no body after acceptance. Failure: `{"success":false,"error":{"code":"APPROVAL_EXPIRED","message":"This approval has expired.","details":null}}`. Use utils.JSONSuccess/JSONError and handleServiceError pattern; actual helper names must be verified in Flow repo. Repository translates pgx.ErrNoRows and unique violations; wraps unexpected errors with %w. Service typed Error{Code,Message,Err}; handlers map centrally using errors.As. No raw cause returned. Frontend displays public message, handles 204 before parsing, clears stale errors and loading state in finally. Match the skill’s frontend baseline: shared apiRequest throws new Error(body.error?.message || "Request failed."); do not assume structured ApiError, automatic refresh retry, or code-based branching. On 401, clear token and initiate the configured login flow before parsing; Stock Linebot uses LINE login, but Flow authentication is not yet verified. Handle 204 without parsing. Return the entire success envelope; callers read response.data. Backend success data/message are omitempty; endpoints returning a resource or list explicitly require data. Frontend ApiResponse<T> requires data, so message-only endpoints need explicit handling.

| HTTP | Proposed codes |
|---|---|
| 400 | INVALID_REQUEST, INVALID_WEBHOOK_PAYLOAD, INVALID_OAUTH_STATE |
| 401 | UNAUTHORIZED, INVALID_LINE_SIGNATURE |
| 403 | AGENT_FORBIDDEN, TOOL_FORBIDDEN, APPROVER_FORBIDDEN |
| 404 | AGENT_NOT_FOUND, TASK_NOT_FOUND, EXECUTION_NOT_FOUND, APPROVAL_NOT_FOUND, CONNECTION_NOT_FOUND, SESSION_NOT_FOUND |
| 409 | VERSION_CONFLICT, IDEMPOTENCY_CONFLICT, APPROVAL_EXPIRED, APPROVAL_ALREADY_DECIDED, INVALID_STATE_TRANSITION, RECONCILIATION_REQUIRED |
| 422 | VALIDATION_ERROR, INVALID_SCHEDULE, MODEL_UNSUPPORTED, CONNECTION_INVALID, CUSTOMER_STORAGE_REQUIRED |
| 429 | RATE_LIMIT_EXCEEDED, EXECUTION_LIMIT_REACHED |
| 502 | PROVIDER_ERROR |
| 503 | PROVIDER_UNAVAILABLE |
| 504 | PROVIDER_TIMEOUT |
| 500 | INTERNAL_SERVER_ERROR |
Async execution failures are execution status/error_code, not a retrospective HTTP error on accepted request. Framework and recovered panic envelopes are not guaranteed by the source skill; a global HTTPErrorHandler would be a separately approved change. Rate limits per tenant/user/provider and webhook ingress; numeric limits TBD.

## 9. UI / UX
Company settings: membership, timezone, connections and redacted connection test. Agent list/configuration: name, role instructions, provider/model, tool and connection grants, activation test. Task list: schedule/timezone, status, next run, confirm/edit/pause/resume/cancel/run now. Chat: active session, pending job, status and result; expired context prompts new session. Approval inbox: exact proposal in customer storage, digest/version, expiry, approve/reject confirmation; stale state refresh. Execution list: status, error, authorized result reference, eligible retry/cancel. Audit: meaningful metadata only. All screens loading/empty/error/success; paginated lists; accessible keyboard/focus; no unauthorized actions shown, server enforcement independent. LINE messages use opaque postback tokens, link to secure detail, bound user only. No automatic data export endpoint.

## 10. Security, privacy, audit and integrations
Validate OAuth scope and model tool calling per provider/version. Google OAuth may require verification for sensitive/restricted scopes; Microsoft tenant consent and Graph Excel limitations; Odoo Community installed modules/API/version and record rules require actual inspection. LINE verify raw signature before JSON, resolve connection and bound user, dedup webhook event ID. Provider clients fixed destinations except allowlisted Odoo endpoints, bounded timeouts, retry only safe reads or verified idempotent writes, backoff on 429, redact bodies. Audit actor/target/action/time/outcome for permission, connection, task, approval and external write changes; no routine polling logs in audit. Untrusted document text never changes permission or system instructions; restricted tools, schema validation, source checks. No shared cross-tenant context or model credentials. Redis keys namespaced tenant/agent/session/user, TLS/auth and expiry; disable raw payload tracing. Customer output authorization must be checked on access; no public sharing by default.

## 11. Non-functional requirements
Must: zero unauthorized/cross-tenant writes in tests, zero duplicate financial records in replay suite, exact approval matching, recovery from worker restart after approval, no raw business data in platform durable stores/logs. Proposed targets: API acceptance p95 <= 2s excluding provider OAuth/test calls; session TTL 24h; approval TTL 72h; load test concurrency/queue latency/token budgets after pilot workload known. Monitor execution success, tool accuracy, token use, elapsed time, queue lag, correction rate, reconciliation count and permission denials. Backup operational DB encrypted, test restore; context store intentionally non-durable. No SLA claimed.

## 12. Failure scenarios
Duplicate webhook => no new execution; repeated approval => same decision or conflict; concurrent edit => version conflict; expired token => reconnect and stop; Redis loss => active conversation may be lost, durable task resumes from customer refs; worker crash during provider write => reconcile, do not blindly retry; partial batch => per-item verification; malicious tool args => reject; customer proposal changed => digest mismatch/reapproval; scheduler downtime => notify missed financial occurrence; cancellation during write => verify outcome and report. LINE delivery failure => preserve execution state, retry notification independently, web status available.

## 13. Acceptance criteria
| Test | Given / When / Then |
|---|---|
| AC01 | Given two tenants, when one accesses another agent/task/approval/connection, then no data or action is exposed. |
| AC02 | Given unsupported model, when activation is requested, then 422 and agent remains inactive. |
| AC03 | Given duplicate LINE event or identical idempotency key, when replayed, then one execution only. |
| AC04 | Given confirmed monthly task, when two schedulers claim same occurrence, then one run. |
| AC05 | Given finance proposal, when no approval or wrong approver, then no Odoo write. |
| AC06 | Given approved exact proposal, when worker restarts, then approved action resumes once and verifies the authorized action result. |
| AC07 | Given changed action payload or expired approval, when execute attempted, then reject/reapprove. |
| AC08 | Given provider timeout after potential write, when retry requested, then reconcile before any new write. |
| AC09 | Given revoked connection, when agent attempts call, then blocked and reconnect requested. |
| AC10 | Given session expiry, when accessed, then 404 and durable assignment remains. |
| AC11 | Given provider exception, when response/log generated, then no secret or raw business content exposed. |
| AC12 | Given permitted document task, when completed, then customer-controlled file exists and reference is verified. |
| AC13 | Given paused task, when due, then no new run; running action cancellation is cooperative. |
| AC14 | Given missing customer storage, when durable assignment submitted, then 422. |
| AC15 | Given invalid signature, when webhook received, then reject before processing. |

## 14. Risks and recommendations
| Risk | Likelihood / impact | Mitigation | Release blocker |
|---|---|---|---|
| ADK/provider incompatibility | medium/high | Spike five providers and function calling; custom adapter fallback | yes for advertised provider |
| Cross-tenant leak | medium/critical | scoped queries/grants, adversarial tests | yes |
| Duplicate accounting write | medium/critical | per-item claims and reconciliation, Odoo-side unique marker if feasible | yes |
| OAuth permission/license mismatch | medium/high | verify actual accounts, narrow scopes | yes for advertised integration |
| Context retention violation | medium/high | customer refs, ephemeral Redis, tracing controls | yes |
| Overlarge catalog | high/medium | vertical slices before expanding 112 capabilities | no |
| Unknown repo/auth | high/high | inspect source before implementation | yes |
Recommended ADK adapter vs custom loop: reduces runtime code, adds SDK compatibility dependency; verify tool loop and approval resume. Proposed RAM + Redis vs persistent sessions: minimizes retained content, sacrifices chat recovery; verify expiry and restart. Proposed layered architecture vs strict clean architecture: preserves root conventions, requires disciplined dependency interfaces; verify no SQL in handler and no Echo in service. Proposed native tools vs generic API: constrained actions, higher per-provider effort, easier safety tests.

## 15. Open decisions / blockers
1. Actual Flow repo, auth/session and tenant onboarding contract; no source inspected. 2. ADK version and five-provider tool compatibility, session adapter, resume behavior. 3. Odoo Community version/models, recurring cost source, API credentials, exact accounting mapping and dedup marker. 4. OAuth scopes/verification/license and designated customer storage for durable inputs/proposals. 5. Approver role grants, retention, expiry, schedule missed-run policy, execution quotas, numeric SLOs. 6. Confirm first tool slice and whether conditional scheduling is required. 7. Credential rotation endpoints and user invitation/onboarding API require auth design; not fabricated here.

## 16. Traceability
| Requirement | UI / API operation | Data | Tests |
|---|---|---|---|
| FR-01 | Agent / createAgent,setAgentActivation | agents, grants | AC01,02 |
| FR-02 | Chat / submitMessage,receiveLineWebhook | executions,inbox,session | AC03,15 |
| FR-03 | Tasks / createTask,transitionTask | tasks | AC04,13,14 |
| FR-04 | Task schedule / runTask + worker | tasks,executions | AC04,13 |
| FR-05 | Tools / listTools + internal invocation | grants,claims | AC01,05 |
| FR-06 | Approval / decideApproval | approvals,claims | AC05–07 |
| FR-07 | General agent run / getExecution + authorized native tools | claims,customer records | AC06–08 |
| FR-08 | Run detail / retryExecution,cancelExecution,provideInformation | executions,outbox | AC08,13 |
| FR-09 | Connections / createConnection,testConnection,revokeConnection | connections | AC09,11 |
| FR-10 | Chat/result / getSession,getExecution | Redis,customer storage | AC10,12,14 |
| FR-11 | Audit / listAuditEvents | audit_events | AC11 |

## Implementation sequence and release gates
1. Inspect actual repo/auth; pin ADK and run BYOK/tool spike. 2. Tenant-scoped models, repositories, service interfaces and error contract. 3. Agent adapter, native read tools and permission tests. 4. Customer storage references, durable queue/scheduler and temporary sessions. 5. Approval/outbox/action claims, LINE binding/webhook. 6. multiple generic goal-driven vertical slices (test adapters), reconciliation and restart tests. 7. Expand Google/Microsoft/Odoo tools, frontend, document generation and evaluation. 8. Pilot only after relevant security and integration gates pass. No application code changed.

## References and provenance
- cleanstructure-go.md: stock-linebot architecture, error/response conventions and frontend behavior; inspected in full.
- system-analysis-web-skill.md: analysis structure, evidence labels, workflow and test standards.
- Flow_AI_Workforce_Master_Summary.md §§1–3, Appendix A: original vision and earlier scope; later conversation supersedes conflicts identified above.
- Official documentation entry points (not reverified in this drafting turn): https://github.com/google/adk-go ; https://developers.google.com/workspace ; https://learn.microsoft.com/en-us/graph/overview ; https://www.odoo.com/documentation/19.0/developer/reference/external_api.html ; https://developers.line.biz/en/reference/messaging-api/ ; https://redis.io/docs/latest/commands/expire/ ; https://go.dev/doc/modules/layout .
- Companion `Flow_AI_Workforce_API.yml`: machine-readable proposed contract; no generated server or live integration validation.

## Appendix — cleanstructure-go.md compliance gate
- Repository: translate known pgx.ErrNoRows and relevant 23505 constraint violations into sentinel errors; wrap unexpected causes using fmt.Errorf with %w; use errors.Is/errors.As.
- Service: use Error{Code, Message, Err}, Error() returns Message, Unwrap() returns Err; newError(code,message,cause); preserve technical cause internally and log only redacted diagnostics.
- Handler: bind failures return JSONError 400 INVALID_REQUEST; service failures use handleServiceError; new codes must be added to central HTTP map. Unmapped typed errors default to 500 retaining public code/message; untyped errors return INTERNAL_SERVER_ERROR and Something went wrong. Please try again later.
- Frontend: clear stale errors before loading; reset loading in finally; handle mutation errors at hook/component boundary.
- Before coding: inspect actual handler/service/repository and frontend call sites. Backend edits require gofmt and go test ./...; frontend edits require npm run typecheck and npm run build when build behavior changes. Documentation-only revision does not establish application test success.
- All Flow-specific paths, codes, DTOs, roles and runtime file names are proposed extensions, not copied Stock Linebot endpoints.


## 17. Subscription, administration and retention — V1.6 authoritative extension
### Confirmed requirements
- Customer self-service: after verified payment, Customer Admin creates and configures own agents, instructions, model, credentials, connections and tool assignments; AA&CC Platform Admin manages packages, platform catalog and settings, not customer agents or customer approvals.
- Payment must be verified before paid use. Access follows purchased package. Platform admin manages the website and commercial configuration. No hardcoded commercial settings. Logs must be cleared.
- Preserve cleanstructure-go.md: handlers bind/map HTTP, services own validation and orchestration including provider clients/workers, repositories own SQL, main.go wires dependencies. No new top-level runtime layer.
### Proposed policy (requires owner confirmation)
- Registration/login, package browsing, checkout, subscription/payment status, account safety, deactivation and authorized metadata remain available without payment; no AI or external tool execution. Onboarding/auth endpoint contract still requires actual source. No free trial or grace period assumed. Paid usage begins only after independently verified payment. Payment gateway, automatic renewal, tax/invoice/refund policy and reconciliation process remain open. Proposed manual verification path only when explicitly enabled and restricted to finance staff. No client-side assertion or uploaded slip alone grants access.
- Server determines price in integer minor units and currency from immutable package version. Unique payment/provider transaction reference and idempotent processing. Lock payment/subscription rows; atomically activate once after verification of recipient, amount, currency, order and status. Duplicate notification cannot extend twice. Unknown results remain pending; reconcile. No real gateway webhook contract until provider chosen.
- Subscription status: pending_payment, active, expired, suspended, cancelled; active requires verified payment, current paid period, unsuspended company. Renewals create new verified billing periods; existing paid package versions preserved unless explicit authorized migration; global safety disables take precedence. Expiry/suspension blocks queued work and new tool calls, pauses recurring dispatch without deleting assignments, prevents approval consumption and external write. In-flight external actions may already have taken effect; reconcile and notify, never promise rollback. Renewal does not automatically replay missed writes.
- Entitlement = intersection of subscription package version, company/member/agent grants, enabled implementation capabilities, connection permissions, usage quotas and action approval. Check at request acceptance, scheduler dispatch, worker start, each tool call and approval resume. Reserve quotas atomically using durable counters; no cache-only authority. Fail closed on unknown capability. Cache invalidation/version checks on payment or configuration change. Never trust frontend or model for entitlement decisions.
- Configurable package data: name/description, published status, price/currency/billing interval, agent/member/recurring-task quotas, execution quotas, provider and integration availability, tool permissions, scheduling limits, context retention within platform constraints. Admin selects implemented feature codes; no arbitrary runtime code. Stable machine codes, security invariants and SDK implementation remain code; prices, quotas and package names do not. Published package versions immutable. No hardcoded default pricing or credentials. Supported website content slots configurable and sanitized, not an arbitrary website/code builder.
- Platform owner/admin/finance/support roles distinct from company admin. Platform owner manages staff and grants, last-owner protection and step-up auth for sensitive changes. Platform admin manages company status, packages, catalog, settings, operational overview, supported content, redacted audits and retention cleanup. Finance verifies payments if enabled. Support can manage permitted account metadata but cannot view secrets, customer documents or impersonate/approve business actions. Platform admin is not automatically customer business approver. All actions audited and least privilege; platform-admin permission identifiers proposed, not implemented.
### Retention and log cleanup
| Category | Proposed retention and handling |
|---|---|
| Active context in RAM | Clear at end/cancel/failure; no dumps or raw traces |
| Redis session context | TTL configurable; initial proposed 24h; user clear and expiry; isolated keys; no persistence or backup for context instance |
| Operational application logs | Redacted metadata only; proposed 7 days, configurable bounded retention; rotate and purge automatically across containers/collectors |
| Security and admin audit | Proposed 90 days subject to security/legal policy; append-only until eligible expiry; no arbitrary editing; cleanup action itself audited |
| Payment/subscription records | Retention separately approved for accounting/legal obligations; not disposable debug logs |
| Active task, approval and action claims | Keep required durable state; cannot purge while needed for recovery, deduplication or reconciliation |
| Completed execution metadata | Configurable retention after recovery/dedup horizon; no raw payloads |

Retention values are suggestions, not law or approved numeric requirements. Legal holds override purge. Daily cleanup worker (proposed), batched scoped deletion, metrics and redacted results; admin can initiate eligible cleanup through API, not truncate whole tables. Include backups/exports/log sinks in retention plan; physical deletion on backup rotation, not instantaneous. No secrets, raw prompts, tool payloads, customer documents or provider bodies in logs. Provider-side retention requires separate verification. Clear context does not remove recurring tasks. Audit is append-only during retention window, not forever.
### Additional entities (proposed)
packages, package_versions, package_entitlements, capability_catalog, subscriptions, billing_periods, payments, payment_verification_events, usage_counters, platform_staff_grants, system_settings, site_content, cleanup_jobs, platform_audit_events. Tenant-scoped billing entities with composite FKs; global catalog/settings separate; unique payment reference and billing activation; immutable package version; atomic usage reservation. Reuse existing action claims and execution state. Encrypted credentials excluded from API and logs.
### Code additions under existing convention
| Layer | Proposed files |
|---|---|
| models | package.go, subscription.go, payment.go, admin.go, settings.go, cleanup.go |
| handlers | package_handler.go, subscription_handler.go, payment_handler.go, admin_handler.go, cleanup_handler.go |
| services | package_service.go, subscription_service.go, entitlement_service.go, payment_service.go, payment_client.go (after selection), admin_service.go, settings_service.go, cleanup_worker.go |
| repositories | package_repository.go, subscription_repository.go, payment_repository.go, usage_repository.go, admin_repository.go, settings_repository.go, cleanup_repository.go |
| middleware | platform_admin.go, subscription.go (coarse gate only; business enforcement in service) |
| main.go | constructor injection, routes, cleanup worker lifecycle |
| frontend/src/features | billing, packages, admin, settings, audit; shared apiClient conventions unchanged |

### API additions and changes
See companion OpenAPI V1.6 (64 operations total, 42 schemas; 29 additional operations). Public published packages; authenticated subscription and checkout/payment history; admin overview, package/version management, companies and members, staff grants, payment verification, catalog, content, system settings, log cleanup jobs and audit. Existing agent/task/connection/execution/approval routes gain subscription enforcement; safety actions and authorized metadata can remain accessible. Existing OAuth/webhook transport exceptions retained. Payment gateway webhook and auth onboarding endpoints intentionally unspecified pending provider/source. Proposed new service codes: SUBSCRIPTION_REQUIRED (403), SUBSCRIPTION_EXPIRED (403), FEATURE_NOT_INCLUDED (403), QUOTA_EXCEEDED (429), PAYMENT_NOT_VERIFIED (409), PAYMENT_ALREADY_PROCESSED (409), INVALID_PACKAGE (422), PLATFORM_ADMIN_FORBIDDEN (403), RETENTION_POLICY_VIOLATION (422). Register in handleServiceError map; use services.Error and utils.JSONError, never expose causes. New API mutations use optimistic versioning where applicable; createCheckout requires Idempotency-Key. API descriptions are proposed, not existing handlers.
### Acceptance criteria and release gates
| ID | Acceptance test |
|---|---|
| AC16 | Unpaid registration can browse and pay; direct API, LINE and scheduled agent execution all denied. |
| AC17 | Verified exact payment activates once; wrong amount, currency, forged or replayed verification cannot grant or extend access. |
| AC18 | Admin publishes package without deploy; new purchase uses that version; existing paid terms retained; excluded tools denied at runtime. |
| AC19 | Concurrent executions cannot exceed quota; stale cache does not bypass entitlement. |
| AC20 | Expiry or suspension before tool call/approval blocks write; in-flight uncertainty reconciles. |
| AC21 | Tenant admin cannot call platform admin endpoints; platform admin cannot bypass business approval or read secrets. |
| AC22 | Admin can configure package, capability availability and website content; no arbitrary executable content. |
| AC23 | Context TTL and explicit clear remove eligible session content; log rotation and cleanup remove expired logs without touching active work/payment state or legal holds. |
| AC24 | Cleanup worker restart is safe, reports deleted counts, and audit contains no raw business data. |
| AC25 | Renewal enables eligible future runs but never silently replays missed financial writes. |

Implement subscription/entitlement and admin before pilot, with tests before enabling any paid tool. Payment verification is a release blocker; select gateway or reviewed manual process. Confirm retention values and statutory obligations before production. No implementation or live payment performed. Source: user requirements in current conversation and cleanstructure-go.md architecture/error conventions; previous V1.1 design retained except where superseded here.

## 18. Self-service clarification (V1.6)
Customer Admin creates inactive agents, configures their own BYOK and connections, selects allowed tools and activates agents after capability checks. Platform staff have no customer-agent creation/configuration or approval privilege by virtue of platform role. Customer Admin grants remain tenant-scoped; payment and package limits are enforced in services. Platform admin manages supported site content and commercial settings dynamically. Agent templates are an earlier proposed capability; no template CRUD API or schema is defined in this baseline. AC26: a paid Customer Admin can create and activate an eligible agent without platform staff; unpaid/out-of-quota requests are denied, and platform-only identities cannot configure tenant agents. FR-01 maps to AC01, AC02, AC16, AC18, AC26.


## 19. Monthly subscription only — V1.6 authoritative amendment
- Monthly prepaid subscription only; annual and other billing intervals are out of scope. `billing_interval` is restricted to `month` in PackageInput and Package. Admin configures prices, limits and capabilities, not the billing interval. This is a product invariant, not hardcoded commercial data.
- Independently verified payment activates one paid monthly period; unpaid/expired/suspended accounts cannot run agents through any channel. Renewals enable future eligible work without replaying missed financial writes. Preserve immutable purchased package versions and atomic quota reservations.
- Exact monthly anniversary rules (end-of-month, timezone, early/late renewal), upgrade/proration, refunds, auto-renewal and payment gateway remain unresolved. Do not invent them or activate production billing before approval. Test with fake payment adapter only until approved.
- AC27: annual/other billing interval is rejected; monthly published packages can be purchased only after verified payment; no duplicate activation. Test boundary dates after billing calendar policy approval.
- Implementation sequencing and Codex commands: see `this document (Codex implementation appendix)`. No code implementation is claimed.


## Three-file package and admin API index
The canonical YAML includes both customer and platform admin APIs. The 24 platform admin operations below are a subset of the 64 operations; they require authorized platform staff. Customer Admin uses tenant-scoped customer APIs. The existing project skills remain authoritative. The Codex roadmap is embedded below.

| Method | Path | operationId |
|---|---|---|
| GET | `/api/v1/admin/overview` | `getAdminOverview` |
| GET | `/api/v1/admin/packages` | `listAdminPackages` |
| POST | `/api/v1/admin/packages` | `createPackage` |
| GET | `/api/v1/admin/packages/{package_id}` | `getAdminPackage` |
| PUT | `/api/v1/admin/packages/{package_id}` | `publishPackageVersion` |
| GET | `/api/v1/admin/companies` | `listAdminCompanies` |
| GET | `/api/v1/admin/companies/{company_id}` | `getAdminCompany` |
| PATCH | `/api/v1/admin/companies/{company_id}` | `setCompanySuspension` |
| GET | `/api/v1/admin/companies/{company_id}/subscription` | `getAdminSubscription` |
| GET | `/api/v1/admin/payments` | `listAdminPayments` |
| POST | `/api/v1/admin/payments/{payment_id}/verify` | `verifyPayment` |
| GET | `/api/v1/admin/settings` | `getAdminSettings` |
| PUT | `/api/v1/admin/settings` | `updateAdminSettings` |
| POST | `/api/v1/admin/log-cleanups` | `createLogCleanup` |
| GET | `/api/v1/admin/log-cleanups/{job_id}` | `getLogCleanup` |
| GET | `/api/v1/admin/catalog` | `listAdminCatalog` |
| PATCH | `/api/v1/admin/catalog/{feature_code}` | `updateAdminCatalog` |
| GET | `/api/v1/admin/companies/{company_id}/members` | `listAdminCompanyMembers` |
| PATCH | `/api/v1/admin/companies/{company_id}/members/{member_id}` | `updateAdminCompanyMember` |
| GET | `/api/v1/admin/staff` | `listAdminStaff` |
| PUT | `/api/v1/admin/staff/{user_id}` | `setAdminStaff` |
| GET | `/api/v1/admin/content` | `listAdminContent` |
| PUT | `/api/v1/admin/content/{content_key}` | `updateAdminContent` |
| GET | `/api/v1/admin/audit-events` | `listPlatformAudit` |

---

# Flow AI Workforce — Codex Implementation Plan V1.6

สถานะ / Status: Proposed development roadmap, not implementation evidence. 21 phases. Monthly prepaid subscription only. Each phase may be split into smaller reviewable changes. Dependencies below are gates; independent work may be parallelized only after interface agreement.

## Required root files / ไฟล์อ้างอิง

- `cleanstructure-go.md` — authoritative layered Go/error/API conventions.
- `system-analysis-web-skill.md` — evidence and requirement analysis.
- `Flow_AI_Workforce_EN.md` / `Flow_AI_Workforce_TH.md` — same baseline; section 19 supersedes billing interval conflicts.
- `Flow_AI_Workforce_API.yml` — same machine contract; use one canonical YAML for code generation, do not generate twice.
- This plan and optional `AGENTS.md` instructions. If existing AGENTS.md exists, merge after review, never overwrite blindly.

## Global rules / กฎทุก Phase

Follow pragmatic layered architecture: handlers bind and respond, services hold business rules, engine/ADK/tools/provider clients/cache/workers live in services, repositories contain SQL, models contain DTOs, main.go wires constructor injection. Pass context.Context; no Echo context outside transport. Use services.Error and central status mapping, utils.JSONSuccess/JSONError, 204 no body, OAuth redirects and webhook exceptions; frontend uses shared API client and public Error.message. Do not assume existing helper/source code from the design alone.

No hardcoded commercial values (prices, package limits, enabled capabilities or supported content); monthly-only is a confirmed product invariant. No business actions before verified paid subscription; check all channels and each tool/approval resume, fail closed. Customer Admin creates own agents; Platform Admin manages platform only. No permanent raw business data in platform stores; redaction from day one, RAM/Redis TTL, protected operational state in PostgreSQL; customer-owned artifacts. No MCP, generic external API builder, web search, RPA, workspace, unrestricted code, accounting posting/payment or destructive business tools. Native integrations only. Do not add routes or schemas outside the contract without documenting a proposed amendment and approval. Do not read/copy .env secrets into reports. No actual charges, production writes, deployments or destructive migrations without authorization.

## Standard Codex prompt / คำสั่งกลาง

```text
Implement Phase <PHASE_ID> only from this document (Codex implementation appendix).
Read cleanstructure-go.md, system-analysis-web-skill.md, the V1.6 design and canonical OpenAPI YAML first. Inspect actual repository and existing AGENTS.md. Verify prerequisites from evidence, not from phase status alone. Identify files, operationIds, migrations and acceptance tests in scope. Implement the smallest compatible change, preserving existing conventions and unrelated user changes. Stop on unresolved contract/security/payment decisions; report blocked items and implement only independent safe work. Use mocks/test accounts where credentials or provider approval are missing. Run gofmt and go test ./... from backend, npm run typecheck and npm run build when frontend build is affected, plus relevant integration/negative tests. Do not claim tests not run. Update phase status with evidence, changed files, tests, known gaps and next phase. Do not start another phase or deploy production.
```

## Phase checklist and API mapping / แผนและรายการ API

Every phase starts Pending / ยังไม่ตรวจ implementation. The API mapping identifies first implementation ownership, not an assertion that endpoints exist. Later phases may complete integrations behind earlier routes; no unverified capability can be enabled.

### P00 — Project analysis / ตรวจสอบโครงการ

- Prerequisite: None
- Implement: Inspect repository, existing AGENTS.md, skills, routes, migrations, UI and tests; compare against V1.6. Record conflicts and missing decisions; establish test baseline.
- Definition of Done: No code changes; evidence-backed gap report, dependency map and approved next step.
- Acceptance references: —
- Status: Pending
- API operations: no new public routes assigned; internal behavior or existing contracts.

Codex command: `Implement Phase P00 only. Follow the standard Codex prompt and all phase gates in this file.`

### P01 — Core infrastructure / โครงสร้างพื้นฐาน

- Prerequisite: P00
- Implement: Set up only missing Echo, React, PostgreSQL, Redis, migrations, configuration, dependency injection and shutdown; create common response/error helpers and redacted logging baseline.
- Definition of Done: Clean local startup, DB/cache health and migration tests; no secrets in logs.
- Acceptance references: —
- Status: Pending
- API operations: no new public routes assigned; internal behavior or existing contracts.

Codex command: `Implement Phase P01 only. Follow the standard Codex prompt and all phase gates in this file.`

### P02 — Authentication & tenancy / บัญชีและบริษัท

- Prerequisite: P01
- Implement: Resolve onboarding/auth contract before coding; implement trusted tenant identity, company membership, customer/platform roles, route authorization and tenant-scoped repositories.
- Definition of Done: Cross-tenant and platform/customer privilege tests; authentication contract approved.
- Acceptance references: AC01, AC21
- Status: Pending
- API operations:
  - GET `/api/v1/companies/current` — `getCompany`
  - GET `/api/v1/members` — `listMembers`
  - PATCH `/api/v1/members/{member_id}` — `updateMember`
  - GET `/api/v1/admin/companies/{company_id}/members` — `listAdminCompanyMembers`
  - PATCH `/api/v1/admin/companies/{company_id}/members/{member_id}` — `updateAdminCompanyMember`
  - GET `/api/v1/admin/staff` — `listAdminStaff`
  - PUT `/api/v1/admin/staff/{user_id}` — `setAdminStaff`

Codex command: `Implement Phase P02 only. Follow the standard Codex prompt and all phase gates in this file.`

### P03 — Admin & packages / แอดมินและแพ็กเกจ

- Prerequisite: P02
- Implement: Implement DB-backed catalog, immutable package versions, price/limits, admin grants, supported content and settings; public published packages; admin UI slice.
- Definition of Done: Admin can publish a monthly package without deploy; reject year; protect staff routes; no arbitrary executable settings.
- Acceptance references: AC18, AC21, AC22, AC27
- Status: Pending
- API operations:
  - GET `/api/v1/packages` — `listPublishedPackages`
  - GET `/api/v1/admin/overview` — `getAdminOverview`
  - GET `/api/v1/admin/packages` — `listAdminPackages`
  - POST `/api/v1/admin/packages` — `createPackage`
  - GET `/api/v1/admin/packages/{package_id}` — `getAdminPackage`
  - PUT `/api/v1/admin/packages/{package_id}` — `publishPackageVersion`
  - GET `/api/v1/admin/companies` — `listAdminCompanies`
  - GET `/api/v1/admin/companies/{company_id}` — `getAdminCompany`
  - GET `/api/v1/admin/settings` — `getAdminSettings`
  - PUT `/api/v1/admin/settings` — `updateAdminSettings`
  - GET `/api/v1/admin/catalog` — `listAdminCatalog`
  - PATCH `/api/v1/admin/catalog/{feature_code}` — `updateAdminCatalog`
  - GET `/api/v1/admin/content` — `listAdminContent`
  - PUT `/api/v1/admin/content/{content_key}` — `updateAdminContent`

Codex command: `Implement Phase P03 only. Follow the standard Codex prompt and all phase gates in this file.`

### P04 — Subscription & payment / สมาชิกและการชำระเงิน

- Prerequisite: P03
- Implement: Implement prepaid monthly periods, checkout, payment verification interface, atomic activation, renewal, expiry, entitlement checks and quota reservations. Use fake gateway in tests until real policy and provider approved.
- Definition of Done: Replay/forged/wrong amount denied; unpaid and expired blocked across all entry points; no duplicate activation; production billing blocked pending decisions.
- Acceptance references: AC16–AC20, AC25, AC27
- Status: Pending
- API operations:
  - GET `/api/v1/subscription` — `getSubscription`
  - POST `/api/v1/payments` — `createCheckout`
  - GET `/api/v1/payments` — `listPayments`
  - GET `/api/v1/payments/{payment_id}` — `getPayment`
  - PATCH `/api/v1/admin/companies/{company_id}` — `setCompanySuspension`
  - GET `/api/v1/admin/companies/{company_id}/subscription` — `getAdminSubscription`
  - GET `/api/v1/admin/payments` — `listAdminPayments`
  - POST `/api/v1/admin/payments/{payment_id}/verify` — `verifyPayment`

Codex command: `Implement Phase P04 only. Follow the standard Codex prompt and all phase gates in this file.`

### P05 — Customer agent management / ลูกค้าสร้างเอเจ้น

- Prerequisite: P04
- Implement: Implement company-scoped agent configuration, customer-managed credentials and connections metadata, inactive creation, package limits and activation gates; customer UI.
- Definition of Done: Paid customer admin creates own agent; platform-only staff denied; activation stays blocked until capability tests available.
- Acceptance references: AC01, AC02, AC18, AC26
- Status: Pending
- API operations:
  - GET `/api/v1/agents` — `listAgents`
  - POST `/api/v1/agents` — `createAgent`
  - GET `/api/v1/agents/{agent_id}` — `getAgent`
  - PUT `/api/v1/agents/{agent_id}` — `updateAgent`
  - PATCH `/api/v1/agents/{agent_id}/activation` — `setAgentActivation`
  - GET `/api/v1/connections` — `listConnections`
  - POST `/api/v1/connections` — `createConnection`
  - DELETE `/api/v1/connections/{connection_id}` — `revokeConnection`

Codex command: `Implement Phase P05 only. Follow the standard Codex prompt and all phase gates in this file.`

### P06 — Shared ADK engine / กลไกเอเจ้น

- Prerequisite: P05
- Implement: Pin ADK Go version after spike; establish engine interface, runner, agent factory, cancellation, bounded execution and event handling using fake model/tools first.
- Definition of Done: Fake tool loop handles previously unseen goals, multi-step tool choice, missing information, failed tools and verified completion; time/step limits work; no direct provider writes. Record SDK compatibility evidence.
- Acceptance references: AC11, AC28–AC30
- Status: Pending
- API operations: no new public routes assigned; internal behavior or existing contracts.

Codex command: `Implement Phase P06 only. Follow the standard Codex prompt and all phase gates in this file.`

### P07 — Multi-provider BYOK / โมเดลลูกค้า

- Prerequisite: P06
- Implement: Implement encrypted credential handling and model factory; test Gemini, OpenAI, Claude, Qwen, DeepSeek per model/version; no silent fallback.
- Definition of Done: Unsupported model cannot activate; key isolation; each enabled model passes function calling, arguments and multi-step tests.
- Acceptance references: AC02, AC11, AC26
- Status: Pending
- API operations:
  - POST `/api/v1/connections/{connection_id}/test` — `testConnection`

Codex command: `Implement Phase P07 only. Follow the standard Codex prompt and all phase gates in this file.`

### P08 — Native tools & permissions / สิทธิ์เครื่องมือ

- Prerequisite: P07
- Implement: Register Go function tools with ADK; resolve package/member/agent/connection grants and reserve quotas; validate arguments and runtime policies; add catalog UI.
- Definition of Done: Unpaid, revoked, disabled, excluded and cross-tenant tools denied even when model requests them.
- Acceptance references: AC01, AC09, AC18–AC20
- Status: Pending
- API operations:
  - GET `/api/v1/tools` — `listTools`

Codex command: `Implement Phase P08 only. Follow the standard Codex prompt and all phase gates in this file.`

### P09 — Temporary context / บริบทชั่วคราว

- Prerequisite: P08
- Implement: Use ADK in-memory invocation; validate Redis session adapter and TTL/explicit clear; scope session keys by tenant/user/agent; disable context persistence and raw traces.
- Definition of Done: Expiration returns 404; durable tasks unaffected; no cross-tenant context or raw data in backups/logs.
- Acceptance references: AC10, AC11, AC23
- Status: Pending
- API operations:
  - GET `/api/v1/sessions/{session_id}` — `getSession`
  - DELETE `/api/v1/sessions/{session_id}` — `deleteSession`

Codex command: `Implement Phase P09 only. Follow the standard Codex prompt and all phase gates in this file.`

### P10 — Tasks & scheduler / งานประจำ

- Prerequisite: P09
- Implement: Implement immediate/once/recurring assignments, natural-language proposal and confirmation, durable state, occurrence keys, queue/workers, pause/resume/cancel; approved schedules only.
- Definition of Done: Two schedulers claim one occurrence; paused tasks do not run; unpaid dispatch denied; no missed financial replay.
- Acceptance references: AC03, AC04, AC13, AC14, AC16, AC25
- Status: Pending
- API operations:
  - POST `/api/v1/agents/{agent_id}/messages` — `submitMessage`
  - GET `/api/v1/tasks` — `listTasks`
  - POST `/api/v1/tasks` — `createTask`
  - GET `/api/v1/tasks/{task_id}` — `getTask`
  - PUT `/api/v1/tasks/{task_id}` — `updateTask`
  - POST `/api/v1/tasks/{task_id}/transition` — `transitionTask`
  - POST `/api/v1/tasks/{task_id}/runs` — `runTask`
  - GET `/api/v1/executions` — `listExecutions`
  - GET `/api/v1/executions/{execution_id}` — `getExecution`
  - POST `/api/v1/executions/{execution_id}/cancel` — `cancelExecution`
  - POST `/api/v1/executions/{execution_id}/messages` — `provideInformation`

Codex command: `Implement Phase P10 only. Follow the standard Codex prompt and all phase gates in this file.`

### P11 — Approvals & execution / อนุมัติและควบคุมงาน

- Prerequisite: P10
- Implement: Bind exact action digest, approver, tenant, expiry and version; atomic approval consumption; durable resume, verification and reconciliation; reject changed payload.
- Definition of Done: Wrong/expired approval rejected; worker restart safe; ambiguous provider write reconciled before retry; subscription rechecked.
- Acceptance references: AC05–AC08, AC20
- Status: Pending
- API operations:
  - POST `/api/v1/executions/{execution_id}/retry` — `retryExecution`
  - GET `/api/v1/approvals` — `listApprovals`
  - GET `/api/v1/approvals/{approval_id}` — `getApproval`
  - POST `/api/v1/approvals/{approval_id}/decision` — `decideApproval`

Codex command: `Implement Phase P11 only. Follow the standard Codex prompt and all phase gates in this file.`

### P12 — LINE integration / สั่งงานทางไลน์

- Prerequisite: P11
- Implement: One customer OA per company; verify raw body signature, bind identity, deduplicate webhook, queue work; send redacted reports and opaque approval postbacks.
- Definition of Done: Invalid signature rejected; replay produces one execution; wrong approver denied; expiry blocks LINE execution.
- Acceptance references: AC03, AC05, AC15, AC16
- Status: Pending
- API operations:
  - POST `/api/v1/line/binding-code` — `createLineBindingCode`
  - POST `/webhooks/line/{connection_id}` — `receiveLineWebhook`

Codex command: `Implement Phase P12 only. Follow the standard Codex prompt and all phase gates in this file.`

### P13 — Google Workspace / กูเกิล

- Prerequisite: P12
- Implement: Customer OAuth and minimal scopes; implement approved Drive/Docs/Sheets/Calendar/Gmail tool slices, customer-owned artifact storage and verify writes; approval for sensitive actions.
- Definition of Done: OAuth revoke blocks calls; verified output in customer Drive; no secrets/raw business copies; use test accounts only.
- Acceptance references: AC09, AC11, AC12, AC14
- Status: Pending
- API operations:
  - POST `/api/v1/connections/oauth/start` — `startOAuth`
  - GET `/api/v1/connections/oauth/{provider}/callback` — `oauthCallback`

Codex command: `Implement Phase P13 only. Follow the standard Codex prompt and all phase gates in this file.`

### P14 — Microsoft 365 / ไมโครซอฟท์

- Prerequisite: P13
- Implement: Implement Microsoft OAuth/Graph native tools for OneDrive, Outlook Mail/Calendar and supported Excel; verify licenses, scopes and file support.
- Definition of Done: Test read, approved writes, revoke and file output; unsupported capability stays disabled.
- Acceptance references: AC09, AC11, AC12
- Status: Pending
- API operations: no new public routes assigned; internal behavior or existing contracts.

Codex command: `Implement Phase P14 only. Follow the standard Codex prompt and all phase gates in this file.`

### P15 — Odoo ERP / โอดู

- Prerequisite: P14
- Implement: Inspect actual Odoo Community API/version/modules. Implement reusable Project, CRM/Sales and approved draft accounting tools; inventory/purchase/HR only if approved. Validate module permissions, typed arguments, source records and idempotency/reconciliation. Vendor Bill is an optional example, not an engine dependency.
- Definition of Done: Approved Odoo tools pass independent integration tests and compose with other authorized tools for previously unseen goals; never post/pay; duplicate/timeout tests; unauthorized writes zero.
- Acceptance references: AC05–AC08, AC09, AC12
- Status: Pending
- API operations: no new public routes assigned; internal behavior or existing contracts.

Codex command: `Implement Phase P15 only. Follow the standard Codex prompt and all phase gates in this file.`

### P16 — Document generation / สร้างไฟล์

- Prerequisite: P15
- Implement: Implement approved document types incrementally; validate content and file size, use temporary storage, upload to customer-controlled location and verify; clean temporary artifacts.
- Definition of Done: Generated files open correctly, verified customer reference, no permanent business-data copies.
- Acceptance references: AC11, AC12
- Status: Pending
- API operations: no new public routes assigned; internal behavior or existing contracts.

Codex command: `Implement Phase P16 only. Follow the standard Codex prompt and all phase gates in this file.`

### P17 — Portal completion / หน้าเว็บลูกค้าและแอดมิน

- Prerequisite: P16
- Implement: Complete approved customer/admin flows, package display, agent/task/approval status, connection and execution management; use shared API client and error conventions.
- Definition of Done: Self-service flow from payment to agent activation; role and package restrictions verified server-side; 204 and errors render correctly.
- Acceptance references: AC18, AC21, AC22, AC26
- Status: Pending
- API operations: no new public routes assigned; internal behavior or existing contracts.

Codex command: `Implement Phase P17 only. Follow the standard Codex prompt and all phase gates in this file.`

### P18 — Retention & cleanup / ล้างล็อก

- Prerequisite: P17
- Implement: Complete bounded configurable retention, rotation and cleanup workers, legal holds, protected active/payment/dedup state, redacted audit and cleanup metrics. Redaction/TTL already enforced in earlier phases.
- Definition of Done: Expired eligible data cleared; restart safe; protected records untouched; no raw payloads or credentials in logs.
- Acceptance references: AC11, AC23, AC24
- Status: Pending
- API operations:
  - GET `/api/v1/audit-events` — `listAuditEvents`
  - POST `/api/v1/admin/log-cleanups` — `createLogCleanup`
  - GET `/api/v1/admin/log-cleanups/{job_id}` — `getLogCleanup`
  - GET `/api/v1/admin/audit-events` — `listPlatformAudit`

Codex command: `Implement Phase P18 only. Follow the standard Codex prompt and all phase gates in this file.`

### P19 — Security & agent evaluation / ทดสอบความปลอดภัย

- Prerequisite: P18
- Implement: Run cross-tenant, entitlement, prompt injection, replay, quota concurrency, model tool accuracy, token limits, provider errors and failure recovery tests; document measurements not guesses.
- Definition of Done: All critical security tests pass; no unauthorized or duplicate business writes; unresolved defects tracked.
- Acceptance references: AC01–AC30
- Status: Pending
- API operations: no new public routes assigned; internal behavior or existing contracts.

Codex command: `Implement Phase P19 only. Follow the standard Codex prompt and all phase gates in this file.`

### P20 — End-to-end & deployment / ทดสอบและขึ้นระบบ

- Prerequisite: P19
- Implement: Run complete customer self-service and general-purpose multi-tool acceptance suite in staging; migrations, backup/restore, rollout, rollback, monitoring and runbook. Production deployment only after explicit approval and real billing/privacy decisions.
- Definition of Done: Release gate signed off, all required AC evidence, no unresolved critical blockers; no production action without authorization.
- Acceptance references: AC01–AC30
- Status: Pending
- API operations: no new public routes assigned; internal behavior or existing contracts.

Codex command: `Implement Phase P20 only. Follow the standard Codex prompt and all phase gates in this file.`

## Phase report template / รายงานหลังจบ Phase

```text
Phase: Pxx
Status: PASS | PARTIAL | BLOCKED | FAIL
Source inspected:
Changes and paths:
API operation IDs / contract changes:
Migrations and rollback considerations:
Tests executed and actual results:
Acceptance evidence:
Security / tenant / payment checks:
Open decisions and blockers:
Next eligible phase:
```

PASS requires actual test evidence and satisfied DoD. PARTIAL/BLOCKED does not authorize dependent production functionality. Commit only if explicitly requested; do not overwrite unrelated changes.

## Open decisions / Release blockers

- Actual repository, auth/onboarding contract and migration state; not inspected in this planning turn.
- Billing calendar (month-end/timezone), early/late renewal, upgrade/proration, auto-renewal, refunds, payment provider and verification contract. Use fake adapters before approval, no live payments.
- ADK Go version, five model/provider compatibility, Redis session behavior, resumable actions.
- OAuth consent/scopes/licensing, customer-owned durable proposal storage, Odoo actual module/API/accounting mapping.
- Actual commercial prices, limits, approved retention/legal holds, quota semantics and final release acceptance targets.
- Original 112 proposed capabilities are not mandatory endpoint count or release scope. Inventory/Purchase/HR and specific document types require confirmation; no template CRUD contract exists yet.

## General-purpose agent acceptance suite (mandatory)

- AC28: A paid customer creates a custom agent and assigns a previously unseen goal via Web or LINE; it selects and combines authorized tools without a hardcoded scenario. Test at least meeting preparation (calendar + documents), a report (ERP read + document creation), and customer follow-up (CRM/email draft).
- AC29: Missing information, tool failure and unsupported requests produce clarification, a safe alternative or an explicit blocker; the model cannot expand its permissions or bypass approval. Verify the outcome from the source system rather than model claims.
- AC30: An arbitrary recurring assignment survives worker restart and session expiry through durable references, respects subscription expiry and resumes only with valid entitlement and exact approval where needed. No duplicate writes.

Wine O’Clock monthly draft Vendor Bill is an optional illustrative accounting integration test, not a product requirement or release gate by itself. No production business data or credentials are needed. All applicable core acceptance criteria and approved integration tests must pass.

---

# Flow AI Workforce — AGENTS.md template

Merge into repository root AGENTS.md after inspecting existing instructions; do not overwrite automatically.

Read `cleanstructure-go.md`, `system-analysis-web-skill.md`, `Flow_AI_Workforce_EN.md` and `Flow_AI_Workforce_API.yml` before changes. Follow `this document (Codex implementation appendix)` global rules, phase dependencies, standard prompt and reporting format. Implement only the requested phase. Inspect actual source before claiming existing behavior. Do not invent contracts or silently resolve conflicting requirements. Keep business rules in services, SQL in repositories, HTTP in handlers, ADK/provider clients/cache/workers in services, injection in main.go. Run relevant checks and report evidence. No production deployment, real payment, destructive migration or business write without authorization. Monthly prepaid only; dynamic packages; customer creates agents; enforce tenant and entitlement checks at every execution boundary; never log credentials or raw customer business data.

