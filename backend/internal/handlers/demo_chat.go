package handlers

import (
	"errors"
	"net/http"
	"strings"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"
	"flow-ai-workforce/backend/internal/services"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

type Chat struct{ Service *services.DemoChat }

func (h Chat) Submit(c echo.Context) error {
	bearer := demoBearer(c)
	agentID, ok := currentAgentID(c)
	key := strings.TrimSpace(c.Request().Header.Get("Idempotency-Key"))
	if !ok || key == "" || len(key) > 128 {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide an agent UUID and an Idempotency-Key of 1–128 bytes.")
	}
	var input struct {
		Text      string `json:"text"`
		SessionID string `json:"session_id"`
	}
	if !readAgentJSON(c, &input) {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide a message as JSON.")
	}
	entry, err := h.Service.Submit(c.Request().Context(), bearer, agentID, key, input.Text, input.SessionID)
	return chatResponse(c, http.StatusAccepted, entry, "", err)
}

func (h Chat) Get(c echo.Context) error {
	bearer := demoBearer(c)
	id, ok := executionID(c)
	if !ok {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide a valid execution UUID.")
	}
	entry, reply, err := h.Service.Get(c.Request().Context(), bearer, id)
	return chatResponse(c, http.StatusOK, entry, reply, err)
}

func (h Chat) Cancel(c echo.Context) error {
	bearer := demoBearer(c)
	id, ok := executionID(c)
	key := strings.TrimSpace(c.Request().Header.Get("Idempotency-Key"))
	if !ok || key == "" || len(key) > 128 {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide an execution UUID and an Idempotency-Key of 1–128 bytes.")
	}
	entry, err := h.Service.Cancel(c.Request().Context(), bearer, id)
	return chatResponse(c, http.StatusAccepted, entry, "", err)
}

func executionID(c echo.Context) (string, bool) {
	raw := c.Param("execution_id")
	id, err := uuid.Parse(raw)
	return id.String(), err == nil && len(raw) == 36
}

func chatResponse(c echo.Context, status int, execution models.Execution, reply string, err error) error {
	switch {
	case err == nil:
		body := map[string]any{"success": true, "data": execution}
		if reply != "" {
			body["message"] = reply
		}
		return c.JSON(status, body)
	case errors.Is(err, repositories.ErrExecutionMissing):
		return demoError(c, http.StatusNotFound, "EXECUTION_NOT_FOUND", err.Error())
	case errors.Is(err, repositories.ErrExecutionConflict), errors.Is(err, repositories.ErrExecutionAgentInactive):
		return demoError(c, http.StatusConflict, "EXECUTION_CONFLICT", err.Error())
	case errors.Is(err, repositories.ErrExecutionQueueFull):
		return demoError(c, http.StatusTooManyRequests, "EXECUTION_QUEUE_FULL", err.Error())
	case errors.Is(err, services.ErrChatInput), errors.Is(err, services.ErrChatSession):
		return demoError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
	default:
		return agentError(c, err)
	}
}
