package handlers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"flow-ai-workforce/backend/internal/repositories"
	"flow-ai-workforce/backend/internal/services"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

type Line struct{ Service services.Line }

func (h Line) Connect(c echo.Context) error {
	var input struct {
		Challenge string `json:"challenge"`
		AgentID   string `json:"agent_id"`
	}
	if !readAgentJSON(c, &input) {
		return lineInputError(c)
	}
	agent, agentErr := uuid.Parse(input.AgentID)
	if input.Challenge == "" || agentErr != nil {
		return lineInputError(c)
	}
	redirect, err := h.Service.Connect(c.Request().Context(), demoBearer(c), input.Challenge, agent.String())
	if errors.Is(err, services.ErrLineLinkExpired) {
		return demoError(c, http.StatusGone, "LINE_LINK_EXPIRED", err.Error())
	}
	if err != nil {
		return connectionError(c, err)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": map[string]string{"authorization_url": redirect}})
}

func lineInputError(c echo.Context) error {
	return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Open the link from the LINE bot and select an active worker.")
}

func (h Line) Webhook(c echo.Context) error {
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil || len(c.Param("connection_id")) != 36 {
		return c.NoContent(http.StatusNotFound)
	}
	req := c.Request()
	signature := strings.TrimSpace(req.Header.Get("X-Line-Signature"))
	if signature == "" {
		return c.NoContent(http.StatusUnauthorized)
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Response(), req.Body, 1<<20))
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	switch err := h.Service.Receive(ctx, id.String(), signature, raw); {
	case err == nil:
		return c.NoContent(http.StatusOK)
	case errors.Is(err, services.ErrLineSignature):
		return c.NoContent(http.StatusUnauthorized)
	case errors.Is(err, services.ErrLinePayload):
		return c.NoContent(http.StatusBadRequest)
	case errors.Is(err, repositories.ErrConnectionNotFound):
		return c.NoContent(http.StatusNotFound)
	default:
		return c.NoContent(http.StatusServiceUnavailable)
	}
}
