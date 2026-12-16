# Frontend ↔ Backend handoff

What the web app calls, what the backend (`origin/unik` @ `17c06dc`) already has, and what
the frontend does until the rest ships. Every API call lives in
`src/services/api/flowApi.ts`. Types are in `src/types/api.ts` (fields marked
"UI proposal" are not in API contract V1.6 yet).

## Run against the backend

```sh
cd frontend
cp .env.example .env.local      # VITE_USE_MOCKS=false = real backend (the default)
npm install
npm run dev                     # /api is forwarded to FLOW_BACKEND_ORIGIN (default http://localhost:8180)
```

| Variable | Purpose |
|---|---|
| `VITE_USE_MOCKS` | `true` = built-in sample data, no backend. Anything else = real API. |
| `VITE_AI_MODEL` | Model sent when creating an agent with Gemini. **Must equal backend `GEMINI_MODEL`** (default `gemini-2.5-flash`). |
| `VITE_AI_PROVIDERS` | AI providers the backend accepts, comma list. Default `gemini`. Add `openai,anthropic,deepseek,qwen` as the backend supports them; the UI enables them automatically. |
| `VITE_DEMO_DOC_URL` | Mock mode only: a real Google Doc that the "เปิดเอกสาร" buttons open. Without it the buttons are hidden. |
| `FLOW_BACKEND_ORIGIN` | Dev/preview server only: proxy target for `/api`, `/healthz`, `/webhooks`. |

Google OAuth returns to `FRONTEND_BASE_URL + "/?google=connected|cancelled"`. The app
reads that on `/` and shows the result on the connections page, so `FRONTEND_BASE_URL`
must be the origin the browser uses for the frontend.

## Endpoints

Responses are read from the `{ success, data }` envelope. A 401 signs the user out.
A **404/405 without the error envelope** (Echo's default "route not found") is treated as
"not built yet": list screens show their empty state instead of an error.

Checked against `main` at `1d9f0ff` (15 Dec). Not yet run end to end against a live backend.

| Frontend call | Endpoint | Backend on main |
|---|---|---|
| Sign in (email) | `POST /auth/login` | ✅ |
| Sign in with Google / LINE | browser goes to `GET /auth/{google\|line}/start`; back on `/?login=google\|line` the page calls `POST /auth/{provider}/exchange` (ticket cookie) | ✅ |
| Shop name | `GET /companies/current` | ✅ |
| Connections | `GET /connections?limit=100` | ✅ |
| AI key | `POST /connections` `{provider,label,api_key}` → `POST /connections/{id}/test` | ✅ Gemini only; other providers show "เร็วๆ นี้" (see `VITE_AI_PROVIDERS`) |
| Google Drive | `POST /connections/oauth/start` `{provider:"google",label}` | ✅ |
| LINE OA | `POST /connections` `{provider:"line",label,channel_secret,channel_access_token}` | ✅ The page then shows the webhook URL `<origin>/webhooks/line/{id}` to paste into LINE Developers |
| Link the owner's LINE | owner types `connect` → bot links to `/#line-connect=<challenge>` → page lets the owner pick an active agent → `POST /line/connect {challenge, agent_id}` → browser goes to `authorization_url` | ✅ `410 LINE_LINK_EXPIRED` shows "ลิงก์นี้หมดอายุแล้ว…" |
| Disconnect | `DELETE /connections/{id}` | ✅ |
| Tools to grant | `GET /tools?limit=100` | ✅ |
| Agents | `GET /agents`, `POST /agents`, `PUT /agents/{id}` (If-Match), `PATCH /agents/{id}/activation` | ✅ |
| Web chat | `POST /agents/{id}/messages` → poll `GET /executions/{id}`; the reply text is read from the envelope's `message` | ✅ |
| Activity | `GET /executions?limit=20` | ✅ |
| Brief / schedules | `GET /tasks`, `POST /tasks`, `POST /tasks/{id}/transition` | ✅ |
| Approvals | `GET /approvals`, `POST /approvals/{id}/decision` | ✅ `document_edit` is shown as before/after text |

The challenge from `#line-connect=` is kept in session storage for 10 minutes, so an owner who
has to sign in first still lands on the linking page afterwards.

Open gaps on the backend side:
- **Owner link status.** Connections don't report whether the owner's LINE is linked, so the page
  remembers it in this browser after the owner presses "ผูกเสร็จแล้ว". A capability such as
  `owner_linked` on the LINE connection would let every browser see it.
- **Execution steps.** Executions have no `steps`, so chat shows the rotating "กำลังคิด…" labels
  instead of each tool call.
- **Token lifetime.** Access tokens last 15 minutes with no refresh, so a longer showcase signs out.

### How the frontend creates an agent

Matches `DemoAgents.validate` on the backend:

```json
{
  "name": "AI ผู้บริหาร",
  "instructions": "…",
  "model_connection_id": "<AI connection id>",
  "model": "gemini-2.5-flash",
  "tool_ids": ["search_drive_files", "read_drive_file", "create_google_document", "prepare_google_update"],
  "connection_ids": ["<Google Drive connection id>"]
}
```

- `tool_ids` = whatever `GET /tools` returns (empty until Google Drive is connected).
- `connection_ids` = the one Google connection, only when `tool_ids` is not empty.
- No extra fields are sent (the handler uses `DisallowUnknownFields`).
- Checked against a stand-in server that applies the same rules: accepted.

## Fields the screens can use when the backend adds them

All optional. The UI works without them and gets richer when they appear.

| Object | Field | Used for |
|---|---|---|
| Agent | `department`: `ceo\|sales\|project\|finance\|hr\|marketing\|other` | Groups agents by department. **Until then the browser remembers it in localStorage** (`flow.agentDepartments`), so it is lost on another device. Adding it means also allowing it in `AgentInput`. |
| Execution | `request` (text the owner sent), `channel`: `line\|web\|routine` | Activity title and source |
| Execution | `steps[]`: `{id, label, detail?, tool, state, at?}` — `tool`: line/drive/docs/ai/schedule/approval, `state`: done/current/waiting/failed | The step-by-step timeline (search Drive → read → write Doc) |
| Execution | `result`: `{title, url, summary?}` | Result card and "เปิดเอกสาร". If absent, an `https://` `result_ref` is used as the link. `summary` is split on `" · "` into Brief bullet points. |
| Task | `schedule_text` (e.g. "ทุกวันจันทร์ 8 โมง"), `last_run`: `{at, status}` | Brief list |
| Approval | `agent_id`, `document`: `{title,url}`, `summary`, `changes[]`: `{section, before, after}`, `requested_at` | Before/after view in the approval inbox |

Notes:
- The "run in 1 minute" demo button creates a `once` task and then immediately sends
  `transition {action:"confirm"}`, because new tasks start in `pending_confirmation`.
- Decisions send `{decision, action_digest, version}`, as the contract requires.
- The demo token lasts 15 minutes (`DemoTokenLifetime`). A pitch longer than that will be
  signed out mid-demo; consider a longer lifetime for the demo account.

## "AI is working" feedback

**Web chat** (`/chat`): after `POST /agents/{id}/messages`, the page polls
`GET /executions/{id}` every 2 s while the status is `queued`, `running` or `verifying`.
It shows each finished step and the current one with a thinking animation, then the result.
Without `steps` it still animates, cycling general phases ("กำลังคิด", "กำลังหาข้อมูล"…).
So `GET /executions/{execution_id}` and `steps[]` are what make this look alive.

**LINE** is the backend's job (the web app cannot draw inside LINE):
1. On a webhook message, call `POST https://api.line.me/v2/bot/chat/loading/start`
   with `{"chatId": "<userId>", "loadingSeconds": 60}` (5–60, steps of 5). LINE shows its
   typing dots in the 1:1 chat. They disappear when the OA sends a message or time runs out.
   Works in 1:1 chats only, and only while the owner has the chat open.
2. If the job runs past ~50 s, call it again to extend. Optionally send one short
   "กำลังค้นเอกสารใน Drive…" message for long jobs; avoid a message per step (push quota).
3. Finish with the result Flex message (doc link / schedule confirm / approval buttons).
Docs: https://developers.line.biz/en/docs/messaging-api/use-loading-indicator/

## Sign in with LINE / Google

Uses the backend on `main` as it is:

1. The button sends the browser to `/api/v1/auth/{provider}/start`.
2. The backend redirects back to `FRONTEND_ORIGIN/?login=google|line` with a ticket cookie.
3. The page calls `POST /api/v1/auth/{provider}/exchange` (no body) and stores the access token.
4. `?login=<provider>_failed`, `<provider>_unavailable` and `google_workspace_failed` show a Thai
   error on the sign-in page.

The LINE button uses a stand-in icon; replace it with the official LINE Login button asset
(LINE's brand guidelines) before going live.

## One chat per agent

The chat page has a tab for each active agent, and each agent keeps its own conversation
(`/chat?agent=<id>` opens one directly). It still uses only `POST .../messages` and `GET` execution.

There is no conversation endpoint yet, so threads live in the browser tab (`sessionStorage`,
key `flow.chat.v1`) and are gone on another device or after the tab closes. To keep them, the backend
could add:

- `GET /api/v1/agents/{id}/conversation`: the messages and execution ids for that agent and user.
- `DELETE` on the same path for "เริ่มแชตใหม่".

Later: let one agent ask another (`@Sales` from the CEO chat) and return the answer as a card.

Question for the backend: can a message be sent as **Chat** (answer straight away, no files) or **Task**
(work in the background, show in activity, notify on LINE when done)? If so, the frontend will add a
Chat / Task toggle above the composer. Until then every message runs as a task, as it does now.
