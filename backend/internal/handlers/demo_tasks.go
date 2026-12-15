package handlers

import (
	"errors"
	"net/http"
	"reflect"
	"strings"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"
	"flow-ai-workforce/backend/internal/services"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

func validRouteUUID(c echo.Context, key string) (string, bool) {
	raw := c.Param(key)
	id, err := uuid.Parse(raw)
	return id.String(), err == nil && id.String() == raw
}

func taskError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, repositories.ErrTaskMissing):
		return demoError(c, http.StatusNotFound, "TASK_NOT_FOUND", err.Error())
	case errors.Is(err, repositories.ErrTaskState):
		return demoError(c, http.StatusConflict, "INVALID_STATE_TRANSITION", err.Error())
	case errors.Is(err, services.ErrTaskInput):
		return demoError(c, http.StatusUnprocessableEntity, "INVALID_SCHEDULE", err.Error())
	case errors.Is(err, services.ErrTaskStorage):
		return demoError(c, http.StatusUnprocessableEntity, "CUSTOMER_STORAGE_REQUIRED", err.Error())
	case errors.Is(err, services.ErrChatSession):
		return demoError(c, http.StatusNotFound, "SESSION_NOT_FOUND", err.Error())
	default:
		return agentError(c, err)
	}
}

func badTaskRequest(c echo.Context) error {
	return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide the resource UUID, valid input, and required request headers.")
}

func taskResponse(c echo.Context, status int, data any, err error) error {
	if err != nil {
		return taskError(c, err)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(status, map[string]any{"success": true, "data": data})
}

func (h Chat) ListTasks(c echo.Context) error {
	page, pageOK := connectionPageValue(c.QueryParam("page"), 1, 1000000)
	limit, limitOK := connectionPageValue(c.QueryParam("limit"), 20, 100)
	if !pageOK || !limitOK {
		return badTaskRequest(c)
	}
	tasks, total, err := h.Service.Tasks(c.Request().Context(), demoBearer(c), limit, (page-1)*limit)
	if err != nil {
		return taskError(c, err)
	}
	return writeAgentPage(c, tasks, page, limit, total)
}

func (h Chat) ListExecutions(c echo.Context) error {
	page, pageOK := connectionPageValue(c.QueryParam("page"), 1, 1000000)
	limit, limitOK := connectionPageValue(c.QueryParam("limit"), 20, 100)
	if !pageOK || !limitOK {
		return badTaskRequest(c)
	}
	items, total, err := h.Service.ListExecutions(c.Request().Context(), demoBearer(c), limit, (page-1)*limit)
	if err != nil {
		return taskError(c, err)
	}
	return writeAgentPage(c, items, page, limit, total)
}

func (h Chat) GetTask(c echo.Context) error {
	id, ok := validRouteUUID(c, "task_id")
	if !ok {
		return badTaskRequest(c)
	}
	t, err := h.Service.Task(c.Request().Context(), demoBearer(c), id)
	return taskResponse(c, http.StatusOK, t, err)
}

func (h Chat) CreateTask(c echo.Context) error {
	var input models.TaskInput
	if !readAgentJSON(c, &input) || !taskRequestKey(c) {
		return badTaskRequest(c)
	}
	id, err := uuid.Parse(input.InstructionRef)
	if err != nil {
		return badTaskRequest(c)
	}
	t, err := h.Service.Task(c.Request().Context(), demoBearer(c), id.String())
	if err != nil {
		return taskError(c, err)
	}
	if !reflect.DeepEqual(t.TaskInput, input) {
		return taskError(c, services.ErrTaskInput)
	}
	return taskResponse(c, http.StatusCreated, t, nil)
}

func (h Chat) UpdateTask(c echo.Context) error {
	id, ok := validRouteUUID(c, "task_id")
	version, versionOK := agentVersion(c)
	var input models.TaskInput
	if !ok || !versionOK || !readAgentJSON(c, &input) {
		return badTaskRequest(c)
	}
	t, err := h.Service.UpdateTask(c.Request().Context(), demoBearer(c), id, version, input)
	return taskResponse(c, http.StatusOK, t, err)
}

func taskRequestKey(c echo.Context) bool {
	key := strings.TrimSpace(c.Request().Header.Get("Idempotency-Key"))
	return key != "" && len(key) <= 128
}

func (h Chat) TransitionTask(c echo.Context) error {
	id, ok := validRouteUUID(c, "task_id")
	var input struct {
		Action  string `json:"action"`
		Version int64  `json:"version"`
	}
	if !ok || !taskRequestKey(c) || !readAgentJSON(c, &input) || input.Version < 1 {
		return badTaskRequest(c)
	}
	t, err := h.Service.TransitionTask(c.Request().Context(), demoBearer(c), id, input.Action, input.Version)
	return taskResponse(c, http.StatusOK, t, err)
}

func (h Chat) RunTask(c echo.Context) error {
	id, ok := validRouteUUID(c, "task_id")
	if !ok || !taskRequestKey(c) {
		return badTaskRequest(c)
	}
	job, err := h.Service.RunTask(c.Request().Context(), demoBearer(c), id, strings.TrimSpace(c.Request().Header.Get("Idempotency-Key")))
	return taskResponse(c, http.StatusAccepted, job, err)
}

func (h Chat) GetSession(c echo.Context) error    { return h.session(c, false) }
func (h Chat) DeleteSession(c echo.Context) error { return h.session(c, true) }

func (h Chat) session(c echo.Context, clear bool) error {
	id, ok := validRouteUUID(c, "session_id")
	if !ok {
		return badTaskRequest(c)
	}
	data, err := h.Service.Session(c.Request().Context(), demoBearer(c), id, clear)
	if err == nil && clear {
		return c.NoContent(http.StatusNoContent)
	}
	return taskResponse(c, http.StatusOK, data, err)
}

func (h Chat) FollowUp(c echo.Context) error {
	id, ok := executionID(c)
	var input struct {
		Text      string `json:"text"`
		SessionID string `json:"session_id"`
	}
	if !ok || !taskRequestKey(c) || !readAgentJSON(c, &input) {
		return badTaskRequest(c)
	}
	job, err := h.Service.FollowUp(c.Request().Context(), demoBearer(c), id, strings.TrimSpace(c.Request().Header.Get("Idempotency-Key")), input.Text, input.SessionID)
	return chatResponse(c, http.StatusAccepted, job, "", err)
}
