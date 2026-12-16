# Flow frontend integration plan

The pulled frontend passed a clean dependency install, TypeScript checking, and a production build. Mock sign-in was verified in Chrome and opened the overview page. The next milestone is a real browser login followed by one successful agent reply.

## 1. Start in real API mode

- Use the frontend and backend services in the same Compose stack, with PostgreSQL and Redis ready.
- Set `VITE_USE_MOCKS=false` for the frontend build. Restarting a preview of a mock build requires rebuilding it with the real-mode setting.
- Confirm the frontend proxy reaches `http://backend:8180` inside Compose. A frontend run directly on the host uses `http://localhost:8180` by default.
- Check that `VITE_AI_MODEL` matches the backend's configured Gemini model for worker creation. Check that `FRONTEND_BASE_URL` matches the browser origin used for OAuth.

**Pass when** `GET /healthz` returns HTTP 200 through the frontend origin.

## 2. Verify login and workspace data

- Use demo email/password to test `POST /api/v1/auth/login`.
- Confirm the browser uses the returned bearer token for `GET /api/v1/companies/current`, `GET /api/v1/connections`, and `GET /api/v1/agents`.
- Check the expired-session flow and verify the user can sign in again.

**Pass when** the browser displays the demo workspace's real company, connections, and workers.

## 3. Verify web chat

- Use an active worker with a tested Gemini connection.
- Submit a message to `POST /api/v1/agents/{agent_id}/messages` with an idempotency key. Poll `GET /api/v1/executions/{execution_id}` and display the reply from the response envelope's `message` field.
- Retain the returned `session_id` for follow-up messages to the same worker. Verify the UI shows a useful status when a run fails or requires input.

**Pass when** a real agent answer appears in chat and a follow-up can refer to the preceding turn. Steps 1–3 complete the first milestone.

## 4. Verify Google sign-in and Docs approval

- Test the combined Google sign-in from the frontend origin. Start the workspace authorization through `GET /api/v1/auth/google/start?workspace=true`, complete the callback and exchange, and verify the worker has the granted tools and connections.
- Search Drive and open a returned source link. Propose a text replacement in a test Google Doc.
- Verify the approval review shows the exact change. Test rejection and approval on separate proposals.

**Pass when** rejection leaves the test document intact and approval updates the original document and returns a verified link.

## 5. Show scheduled results in web chat

- Confirm a one-minute assignment from the website and record the task ID.
- Discover its scheduled execution through `GET /api/v1/executions` using `task_id`. Fetch the matching execution detail for the reply and display it once in the chat.
- Show schedule confirmation and execution status distinctly. Check a completed run, a failed run, and whether the result remains discoverable after refresh while its reply is still cached.

**Pass when** the scheduled brief appears automatically in the web chat after confirmation.

## 6. Verify LINE, Gmail, and Calendar

- Verify the LINE webhook and worker binding. Confirm a one-time schedule in LINE and wait for the bot to post the result.
- Read a Gmail brief and test an email approval using an address you control.
- Propose a Calendar event with no guests. Confirm the details, approve it, and open the verified event link.

**Pass when** LINE acknowledges the schedule and posts the result, and the Gmail and Calendar tests each produce one verified outcome after approval.

## Integration checklist

- [x] Real API mode and proxied health check
- [x] Demo login and live workspace data
- [x] Real web chat and follow-up context
- [ ] Combined Google sign-in and verified Docs approval
- [ ] Scheduled results visible in web chat
- [ ] LINE delivery, Gmail approval, and Calendar approval

The live browser test passed for a one-time synthetic assignment. The confirmation appeared in web chat and the result arrived there without another message. Refresh and failure cases remain to be checked.

The frontend handoff lists the current API calls and expectations. Use it alongside the API contract and the registered backend routes when checking a mismatch.

- [Frontend handoff](frontend/BACKEND_HANDOFF.md)
- [API contract](Flow_AI_Workforce_API.yml)
- [Backend routes](backend/main.go)

## API inventory

These are the routes registered by the current backend. Steps show where to verify each route. OAuth callbacks are invoked by the identity provider through the browser, and LINE sends webhook requests directly to Flow.

### Readiness

| Method | Route | Backend handler | Plan step |
|---|---|---|---|
| `GET` | `/healthz` | `handlers.Readiness` | 1 |

### Authentication and workspace

| Method | Route | Backend handler | Plan step |
|---|---|---|---|
| `POST` | `/api/v1/auth/login` | `handlers.DemoLogin` | 2 |
| `GET` | `/api/v1/companies/current` | `handlers.CurrentCompany` | 2 |
| `GET` | `/api/v1/auth/google/start` | `googleSignIn.Start` | 4 |
| `GET` | `/api/v1/auth/google/callback` | `googleSignIn.Callback` | 4 |
| `POST` | `/api/v1/auth/google/exchange` | `googleSignIn.Exchange` | 4 |
| `GET` | `/api/v1/auth/line/start` | `lineSignIn.Start` | 6 |
| `GET` | `/api/v1/auth/line/callback` | `lineSignIn.Callback` | 6 |
| `POST` | `/api/v1/auth/line/exchange` | `lineSignIn.Exchange` | 6 |

### Google and LINE connections

| Method | Route | Backend handler | Plan step |
|---|---|---|---|
| `POST` | `/api/v1/connections/oauth/start` | `oauthHandler.Start` | 4 |
| `GET` | `/api/v1/connections/oauth/{provider}/callback` | `oauthHandler.Callback` | 4 |
| `GET` | `/api/v1/connections` | `connectionHandler.List` | 2 |
| `POST` | `/api/v1/connections` | `connectionHandler.Create` | 2 |
| `POST` | `/api/v1/connections/{connection_id}/test` | `connectionHandler.Test` | 2 |
| `DELETE` | `/api/v1/connections/{connection_id}` | `connectionHandler.Revoke` | 2 |
| `POST` | `/api/v1/line/connect` | `lineHandler.Connect` | 6 |
| `POST` | `/webhooks/line/{connection_id}` | `lineHandler.Webhook` | 6 |

### Workers and tools

| Method | Route | Backend handler | Plan step |
|---|---|---|---|
| `GET` | `/api/v1/agents` | `agentHandler.List` | 2 |
| `POST` | `/api/v1/agents` | `agentHandler.Create` | 2 |
| `GET` | `/api/v1/agents/{agent_id}` | `agentHandler.Get` | 2 |
| `PUT` | `/api/v1/agents/{agent_id}` | `agentHandler.Update` | 2 |
| `PATCH` | `/api/v1/agents/{agent_id}/activation` | `agentHandler.Activate` | 2 |
| `GET` | `/api/v1/tools` | `agentHandler.ListTools` | 2 |

### Chat, executions, and sessions

| Method | Route | Backend handler | Plan step |
|---|---|---|---|
| `POST` | `/api/v1/agents/{agent_id}/messages` | `chatHandler.Submit` | 3 |
| `GET` | `/api/v1/executions/{execution_id}` | `chatHandler.Get` | 3 |
| `GET` | `/api/v1/executions` | `chatHandler.ListExecutions` | 3 |
| `POST` | `/api/v1/executions/{execution_id}/messages` | `chatHandler.FollowUp` | 3 |
| `POST` | `/api/v1/executions/{execution_id}/cancel` | `chatHandler.Cancel` | 3 |
| `GET` | `/api/v1/sessions/{session_id}` | `chatHandler.GetSession` | 3 |
| `DELETE` | `/api/v1/sessions/{session_id}` | `chatHandler.DeleteSession` | 3 |

### Tasks and scheduling

| Method | Route | Backend handler | Plan step |
|---|---|---|---|
| `GET` | `/api/v1/tasks` | `chatHandler.ListTasks` | 5 |
| `POST` | `/api/v1/tasks` | `chatHandler.CreateTask` | 5 |
| `GET` | `/api/v1/tasks/{task_id}` | `chatHandler.GetTask` | 5 |
| `PUT` | `/api/v1/tasks/{task_id}` | `chatHandler.UpdateTask` | 5 |
| `POST` | `/api/v1/tasks/{task_id}/transition` | `chatHandler.TransitionTask` | 5 |
| `POST` | `/api/v1/tasks/{task_id}/runs` | `chatHandler.RunTask` | 5 |

### Approvals

| Method | Route | Backend handler | Plan step |
|---|---|---|---|
| `GET` | `/api/v1/approvals` | `chatHandler.ListApprovals` | 4, 6 |
| `GET` | `/api/v1/approvals/{approval_id}` | `chatHandler.GmailApproval` | 4, 6 |
| `POST` | `/api/v1/approvals/{approval_id}/decision` | `chatHandler.DecideGmailApproval` | 4, 6 |
