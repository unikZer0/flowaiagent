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

func (h Chat) GmailApproval(c echo.Context) error {
	id, err := uuid.Parse(c.Param("approval_id"))
	if err != nil {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide an approval UUID.")
	}
	result, err := h.Service.GmailApproval(c.Request().Context(), demoBearer(c), id.String())
	return gmailApprovalResponse(c, result, err)
}

func (h Chat) DecideGmailApproval(c echo.Context) error {
	id, err := uuid.Parse(c.Param("approval_id"))
	key := strings.TrimSpace(c.Request().Header.Get("Idempotency-Key"))
	var input struct {
		Decision string `json:"decision"`
		Digest   string `json:"action_digest"`
		Version  int64  `json:"version"`
	}
	if err != nil || key == "" || len(key) > 128 || !readAgentJSON(c, &input) {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide the approval ID, decision, digest, version, and Idempotency-Key.")
	}
	result, err := h.Service.DecideGmailApproval(c.Request().Context(), demoBearer(c), id.String(), input.Decision, input.Digest, input.Version)
	return gmailApprovalResponse(c, result, err)
}

func gmailApprovalResponse(c echo.Context, result models.GmailApproval, err error) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	switch {
	case err == nil:
		return c.JSON(http.StatusOK, map[string]any{"success": true, "data": result})
	case errors.Is(err, repositories.ErrApprovalUnavailable):
		return demoError(c, http.StatusConflict, "APPROVAL_UNAVAILABLE", err.Error())
	case errors.Is(err, services.ErrGmailApprovalStorage), errors.Is(err, services.ErrGmailDraft):
		return demoError(c, http.StatusUnprocessableEntity, "GMAIL_APPROVAL_INVALID", err.Error())
	default:
		return demoServiceError(c, err)
	}
}

func (h Chat) ListApprovals(c echo.Context) error {
	page, pageOK := connectionPageValue(c.QueryParam("page"), 1, 1000000)
	limit, limitOK := connectionPageValue(c.QueryParam("limit"), 20, 100)
	if !pageOK || !limitOK {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Invalid pagination parameters.")
	}
	items, total, err := h.Service.ListApprovals(c.Request().Context(), demoBearer(c), limit, (page-1)*limit)
	if err != nil {
		return demoServiceError(c, err)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return writeAgentPage(c, items, page, limit, total)
}
