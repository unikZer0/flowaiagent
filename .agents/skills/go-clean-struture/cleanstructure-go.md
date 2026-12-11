---
name: stock-linebot-architecture
description: Implement and review changes in this stock_linebot project using its existing architecture, Go error handling, API response contracts, and frontend error messages.
---

# Stock Linebot architecture and error conventions

Use paths below relative to the repository root. Read the relevant source before changing behavior; this skill documents existing conventions rather than introducing an architecture migration.

## Architecture

The backend uses a pragmatic, layered Clean Architecture style. It is not a strict separation into domain, application, and infrastructure packages: services import repository sentinel errors, provider clients and workers live in services, and models include API DTOs.

```text
HTTP request
  -> middleware (authentication, administrator access, rate limits, LINE signature)
  -> handlers (HTTP binding and response mapping)
  -> services (use cases, validation, business rules)
  -> store/provider/cache interfaces
  -> repositories / provider clients / Redis adapters
  -> PostgreSQL / stock providers / LINE / Redis
```

| Location | Responsibility |
| --- | --- |
| `backend/main.go` | Composition root: construct adapters, inject dependencies, register `/api/v1` routes and `/webhooks/line`, start workers, shut down. |
| `backend/internal/models/` | Shared data structures, request/response DTOs, JSON tags. |
| `backend/internal/handlers/` | Read HTTP inputs and identity, bind requests, call services with request context, map results/errors to HTTP. |
| `backend/internal/services/` | Business validation and orchestration; consumer-owned interfaces such as `AlertStore`; provider clients, cache adapters, background workers. |
| `backend/internal/repositories/` | Parameterized PostgreSQL queries, transactions, row scanning, persistence error translation. |
| `backend/internal/utils/` | Configuration and shared JSON response helpers. |
| `backend/middleware/` | JWT authentication, active administrator checks, rate limiting, LINE webhook signature verification. |
| `frontend/src/features/` | Feature-specific components/pages, hooks, services, and types. |
| `frontend/src/services/api/apiClient.ts` | Shared authenticated fetch and API error-to-JavaScript Error conversion. |
| `frontend/src/types/api.ts` | Shared success, pagination, and error response types. |

Keep SQL in repositories and business rules in services. Handlers should not perform database queries. Keep Echo contexts and HTTP response writing out of services and repositories. Pass `context.Context` down from `c.Request().Context()`.

Prefer the existing constructor injection pattern: define the dependency interface where the service consumes it, implement it in an adapter, and wire the concrete implementation in `main.go`. For a complete example, read `alert_handler.go`, `alert_service.go`, and `alert_repository.go` in their respective directories.

Frontend flow is page/component -> hook or feature service -> shared API client -> backend. Feature services define endpoint calls; hooks manage loading/error state; components render messages. Authentication/admin flows may have their own request handling, so inspect those callers before assuming all requests use the shared client.

## Error flow: internal cause to public message

### Repository layer

Return known persistence conditions as sentinel errors, such as `repositories.ErrAlertNotFound` and `repositories.ErrAlertAlreadyExists`. Translate `pgx.ErrNoRows` and relevant constraint violations to those conditions. Preserve unexpected causes with contextual wrapping:

```go
return fmt.Errorf("list alerts: %w", err)
```

Use `errors.Is` for sentinels and `errors.As` for typed errors, including `*pgconn.PgError`. Existing alert persistence recognizes PostgreSQL code `23505` as a unique violation. Preserve transaction rollback/commit handling and user ownership constraints when changing queries.

### Service layer

`backend/internal/services/errors.go` defines:

```go
type Error struct {
    Code    string // Stable machine-readable application code.
    Message string // Public, user-facing explanation.
    Err     error  // Underlying technical cause; not serialized.
}
```

`Error()` returns `Message`; `Unwrap()` returns `Err`. Within the services package, construct these with `newError(code, message, cause)`.

Translate known repository/provider errors into application errors. For example, `mapAlertRepositoryError` converts `ErrAlertAlreadyExists` into `ALERT_ALREADY_EXISTS` with the message `An identical active alert already exists.` Unexpected repository failures become `INTERNAL_SERVER_ERROR` with an operation-specific public message and the original cause attached.

Validation failures can use a nil cause:

```go
return newError("INVALID_TARGET_PRICE", "Target price must be greater than zero.", nil)
```

Keep `Code` stable and uppercase with underscores. Make `Message` a clear explanation of the problem or the next action. Do not put database errors, tokens, provider bodies, or stack traces into public messages or details. Retaining `Err` preserves the cause, but does not automatically log it; inspect the relevant logging path when diagnostics matter.

### Handler and middleware layer

Handlers return `handleServiceError(c, err)` for failed service calls. The shared function currently lives in `backend/internal/handlers/auth_handler.go`, despite being used across features.

It uses `errors.As` to find `*services.Error`, maps its code to an HTTP status, and calls `utils.JSONError` with the public code/message and nil details. An untyped error produces HTTP 500 with code `INTERNAL_SERVER_ERROR` and message `Something went wrong. Please try again later.` A typed error with an unmapped code also produces HTTP 500, but retains its code/message.

Representative mappings (the source map is authoritative):

| HTTP status | Application codes |
| --- | --- |
| 400 | `INVALID_REQUEST`, `INVALID_WEBHOOK_PAYLOAD`, `INVALID_OAUTH_STATE` |
| 401 | `INVALID_CREDENTIALS`, `INVALID_REFRESH_TOKEN`, `REFRESH_TOKEN_EXPIRED`, `REFRESH_TOKEN_REVOKED` |
| 403 | `ACCOUNT_DISABLED`, `ADMIN_FORBIDDEN`, `ADMIN_LOGIN_REQUIRED`, `ALERT_LIMIT_REACHED` |
| 404 | `USER_NOT_FOUND`, `STOCK_NOT_FOUND`, `ALERT_NOT_FOUND`, `CANDLE_DATA_NOT_FOUND` |
| 409 | `ALERT_ALREADY_EXISTS`, `ALERT_NOT_TRIGGERED`, `ALERT_CONDITION_STILL_MET` |
| 422 | `VALIDATION_ERROR`, `INVALID_FILTER`, `INVALID_ALERT_CONDITION`, `INVALID_TARGET_PRICE`, `INVALID_CANDLE_RANGE` |
| 429 | `RATE_LIMIT_EXCEEDED`, `LOGIN_RATE_LIMITED`, `STOCK_PROVIDER_RATE_LIMIT`, `CANDLE_PROVIDER_RATE_LIMIT` |
| 502 | `LINE_AUTH_PROVIDER_ERROR`, `LINE_RICH_MENU_PROVIDER_ERROR` |
| 503 | `STOCK_PROVIDER_UNAVAILABLE`, `CANDLE_PROVIDER_UNAVAILABLE`, `LINE_AUTH_PROVIDER_UNAVAILABLE` |
| 504 | `STOCK_PROVIDER_TIMEOUT`, `CANDLE_PROVIDER_TIMEOUT` |
| 500 | Internal errors and codes missing from the map |

Binding failures typically return `JSONError` directly with HTTP 400 and `INVALID_REQUEST`. Middleware also writes errors directly; for example, missing authentication produces HTTP 401 with `UNAUTHORIZED`. Direct responses can differ from the service map: rich-menu image binding/read failures use HTTP 400, while the mapped service code `INVALID_RICH_MENU_IMAGE` uses HTTP 422.

When introducing a service error code, update the central mapping intentionally. Do not assume Echo framework errors or recovered panics use this envelope: `main.go` installs Logger and Recover middleware but does not configure a custom global `HTTPErrorHandler`.

## Response contracts

Use `backend/internal/utils/response.go` for ordinary JSON responses.

Success via `utils.JSONSuccess(c, status, data, message)`:

```json
{
  "success": true,
  "data": { "id": "example" },
  "message": "Alert created successfully."
}
```

`data` and `message` have `omitempty`: a nil data value or empty message can be omitted. List repositories commonly initialize empty slices so results serialize as `[]`. The frontend `ApiResponse<T>` declares `data` required; account for this existing mismatch on message-only endpoints.

Failure via `utils.JSONError(c, status, code, message, details)`:

```json
{
  "success": false,
  "error": {
    "code": "ALERT_ALREADY_EXISTS",
    "message": "An identical active alert already exists.",
    "details": null
  }
}
```

Backend `details` has no `omitempty`, so nil serializes as null; the frontend type makes it optional. The internal `Err` cause is never part of this response.

Preserve these existing exceptions:

- Alert deletion and logout return `c.NoContent(http.StatusNoContent)` (204), with no JSON body.
- Stock search and paginated administrator lists return `{ "success": true, "data": [], "meta": { "page": 1, "limit": 20, "total": 0 } }`. Reuse the relevant pagination pattern, including `paginatedAdminResponse` for administrator lists.
- OAuth routes can redirect; inspect their handlers rather than forcing a JSON success envelope.

## Frontend error messages

The shared `apiRequest<T>` currently:

1. Starts LINE login and throws an Error when there is no access token.
2. Sends JSON headers and the Bearer access token.
3. On HTTP 401, clears the access token, starts LINE login, and throws a session-expired message before reading the response body.
4. Returns `undefined as T` for HTTP 204 without parsing JSON.
5. Parses JSON for other responses. For a non-OK status, throws `new Error(body.error?.message || "Request failed.")`.
6. Returns the entire success envelope, so callers read `response.data`.

The client currently discards API error codes/details when throwing. Do not document a structured frontend `ApiError`, automatic refresh retry, or code-based UI branching as existing behavior. Network failures and JSON parse failures propagate as native errors.

Follow the existing hook pattern for rendering messages:

```ts
catch (requestError) {
  setError(requestError instanceof Error ? requestError.message : "Could not load alerts.");
}
```

Clear stale errors when beginning a load and reset loading state in `finally`, as in `frontend/src/features/alerts/hooks/useAlerts.ts`. Catch mutation failures at the appropriate hook/component boundary; the alert hook's mutation methods currently propagate failures to callers.

## Applying a change

Trace the affected handler, service interface, adapter, and frontend caller. Add DTO fields in models/types, keep validation in the service, preserve ownership/authentication checks, and wire new dependencies in `main.go` when needed. For an error change, check the cause translation, public code/message, HTTP mapping, JSON envelope, and rendered frontend message together.

For backend code changes, use `gofmt` on edited Go files and run relevant checks from `backend` (normally `go test ./...`). For frontend code changes, run `npm run typecheck` and, when build behavior is affected, `npm run build` from `frontend`. Documentation-only changes need source and skill-format validation rather than application execution. Do not read or copy `.env` secrets into documentation or examples.
