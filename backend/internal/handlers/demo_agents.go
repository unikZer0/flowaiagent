package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"
	"flow-ai-workforce/backend/internal/services"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

type Agents struct {
	Auth    *services.DemoAuth
	Service *services.DemoAgents
	Google  *services.GoogleOAuth
}

func (h Agents) List(c echo.Context) error {
	ctx := c.Request().Context()
	company, err := h.Auth.RecoveryCompany(ctx, demoBearer(c))
	if err != nil {
		return agentError(c, err)
	}
	page, limit, ok := agentPage(c)
	if !ok {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Invalid pagination parameters.")
	}
	agents, total, err := h.Service.List(ctx, company.ID, page, limit)
	if err != nil {
		return agentError(c, err)
	}
	return writeAgentPage(c, agents, page, limit, total)
}

func (h Agents) ListTools(c echo.Context) error {
	ctx := c.Request().Context()
	company, err := h.Auth.RecoveryCompany(ctx, demoBearer(c))
	if err != nil {
		return agentError(c, err)
	}
	page, limit, ok := agentPage(c)
	if !ok {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Invalid pagination parameters.")
	}
	tools, err := h.Service.Tools(ctx, company.ID)
	if err != nil {
		return agentError(c, err)
	}
	start := min((page-1)*limit, len(tools))
	return writeAgentPage(c, tools[start:min(start+limit, len(tools))], page, limit, len(tools))
}

func (h Agents) Get(c echo.Context) error {
	ctx := c.Request().Context()
	company, err := h.Auth.RecoveryCompany(ctx, demoBearer(c))
	if err != nil {
		return agentError(c, err)
	}
	id, ok := currentAgentID(c)
	if !ok {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide a valid agent UUID.")
	}
	entry, err := h.Service.Get(ctx, company.ID, id)
	if err != nil {
		return agentError(c, err)
	}
	var access string
	var calendarAuthorized bool
	if h.Google != nil {
		for _, connection := range entry.ConnectionIDs {
			access, calendarAuthorized, err = h.Google.WorkerGoogleAccess(ctx, company.ID, connection)
			if err == nil {
				break
			}
			if !errors.Is(err, repositories.ErrConnectionNotFound) {
				return agentError(c, err)
			}
		}
	}
	c.Response().Header().Set("ETag", strconv.Quote(strconv.FormatInt(entry.Version, 10)))
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": struct {
		models.Agent
		DriveAccess        string `json:"drive_access,omitempty"`
		CalendarAuthorized bool   `json:"calendar_authorized"`
	}{entry, access, calendarAuthorized}})
}

func (h Agents) Create(c echo.Context) error {
	ctx := c.Request().Context()
	company, err := h.Auth.Company(ctx, demoBearer(c))
	if err != nil {
		return agentError(c, err)
	}
	key := strings.TrimSpace(c.Request().Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 128 {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide an Idempotency-Key header of 1–128 bytes.")
	}
	var input models.AgentInput
	if !readAgentJSON(c, &input) {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide agent configuration as JSON.")
	}
	entry, err := h.Service.Create(ctx, company.ID, key, input)
	return writeAgent(c, http.StatusCreated, entry, err)
}

func (h Agents) Update(c echo.Context) error {
	ctx := c.Request().Context()
	company, err := h.Auth.Company(ctx, demoBearer(c))
	if err != nil {
		return agentError(c, err)
	}
	id, version, ok := agentChange(c)
	if !ok {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide an agent UUID and a positive If-Match version.")
	}
	var input models.AgentInput
	if !readAgentJSON(c, &input) {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide agent configuration as JSON.")
	}
	entry, err := h.Service.Update(ctx, company.ID, id, version, input)
	return writeAgent(c, http.StatusOK, entry, err)
}

func (h Agents) Activate(c echo.Context) error {
	ctx := c.Request().Context()
	company, err := h.Auth.RecoveryCompany(ctx, demoBearer(c))
	if err != nil {
		return agentError(c, err)
	}
	id, version, ok := agentChange(c)
	if !ok {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide an agent UUID and a positive If-Match version.")
	}
	var input struct {
		Active *bool `json:"active"`
	}
	if !readAgentJSON(c, &input) || input.Active == nil {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide an active boolean.")
	}
	entry, err := h.Service.Activate(ctx, company.ID, id, version, *input.Active)
	return writeAgent(c, http.StatusOK, entry, err)
}

func agentPage(c echo.Context) (int, int, bool) {
	page, pageOK := connectionPageValue(c.QueryParam("page"), 1, 1000000)
	limit, limitOK := connectionPageValue(c.QueryParam("limit"), 20, 100)
	return page, limit, pageOK && limitOK
}

func writeAgentPage(c echo.Context, result any, page, limit, total int) error {
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": result,
		"meta": map[string]int{"page": page, "limit": limit, "total": total}})
}

func currentAgentID(c echo.Context) (string, bool) {
	value := c.Param("agent_id")
	id, err := uuid.Parse(value)
	return id.String(), err == nil && len(value) == 36
}

func agentChange(c echo.Context) (string, int64, bool) {
	id, ok := currentAgentID(c)
	version, versionOK := agentVersion(c)
	return id, version, ok && versionOK
}

func agentVersion(c echo.Context) (int64, bool) {
	text := strings.TrimSpace(c.Request().Header.Get("If-Match"))
	if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
		text = text[1 : len(text)-1]
	}
	version, err := strconv.ParseInt(text, 10, 64)
	return version, err == nil && version > 0
}

func readAgentJSON(c echo.Context, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 128*1024))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}

func writeAgent(c echo.Context, status int, entry models.Agent, err error) error {
	if err != nil {
		return agentError(c, err)
	}
	c.Response().Header().Set("ETag", strconv.Quote(strconv.FormatInt(entry.Version, 10)))
	return c.JSON(status, map[string]any{"success": true, "data": entry})
}

func agentError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, repositories.ErrAgentNotFound):
		return demoError(c, http.StatusNotFound, "AGENT_NOT_FOUND", err.Error())
	case errors.Is(err, repositories.ErrAgentVersion), errors.Is(err, repositories.ErrAgentRequestConflict):
		return demoError(c, http.StatusConflict, "AGENT_CONFLICT", err.Error())
	case errors.Is(err, repositories.ErrAgentQuota):
		return demoError(c, http.StatusForbidden, "AGENT_QUOTA_EXCEEDED", err.Error())
	case errors.Is(err, repositories.ErrAgentEntitlement):
		return demoServiceError(c, services.ErrDemoForbidden)
	case errors.Is(err, repositories.ErrAgentConnection), errors.Is(err, repositories.ErrAgentConnectionInactive),
		errors.Is(err, services.ErrAgentInput), errors.Is(err, services.ErrAgentModel), errors.Is(err, services.ErrAgentGrants):
		return demoError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
	default:
		return demoServiceError(c, err)
	}
}
