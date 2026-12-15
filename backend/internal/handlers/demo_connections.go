package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"flow-ai-workforce/backend/internal/repositories"
	"flow-ai-workforce/backend/internal/services"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

type Connections struct {
	Auth      *services.DemoAuth
	Service   *services.DemoConnections
	Google    *services.GoogleOAuth
	Line      services.Line
	Providers interface {
		ConnectionProvider(context.Context, string, string) (string, error)
	}
}

func (h Connections) Create(c echo.Context) error {
	company, err := h.Auth.Company(c.Request().Context(), demoBearer(c))
	if err != nil {
		return connectionError(c, err)
	}
	requestKey := strings.TrimSpace(c.Request().Header.Get("Idempotency-Key"))
	if requestKey == "" || len(requestKey) > 128 {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide an Idempotency-Key header of 1–128 bytes.")
	}
	var input struct {
		Provider   string `json:"provider"`
		Label      string `json:"label"`
		APIKey     string `json:"api_key"`
		LineSecret string `json:"channel_secret"`
		LineToken  string `json:"channel_access_token"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide the connection as JSON.")
	}
	if input.Provider == "line" {
		if input.APIKey != "" {
			return connectionError(c, services.ErrLinePayload)
		}
		entry, err := h.Line.Create(c.Request().Context(), company.ID, requestKey, input.Label, input.LineSecret, input.LineToken)
		return writeConnection(c, http.StatusCreated, entry, err)
	}
	if input.LineSecret != "" || input.LineToken != "" {
		return connectionError(c, services.ErrLinePayload)
	}
	entry, err := h.Service.Create(c.Request().Context(), company.ID, requestKey, input.Provider, input.Label, input.APIKey)
	return writeConnection(c, http.StatusCreated, entry, err)
}

func (h Connections) List(c echo.Context) error {
	company, err := h.Auth.RecoveryCompany(c.Request().Context(), demoBearer(c))
	if err != nil {
		return connectionError(c, err)
	}
	page, pageOK := connectionPageValue(c.QueryParam("page"), 1, 1000000)
	limit, limitOK := connectionPageValue(c.QueryParam("limit"), 20, 100)
	if !pageOK || !limitOK {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Invalid pagination parameters.")
	}
	entries, total, err := h.Service.List(c.Request().Context(), company.ID, page, limit)
	if err != nil {
		return connectionError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": entries,
		"meta": map[string]int{"page": page, "limit": limit, "total": total}})
}

func (h Connections) Test(c echo.Context) error {
	ctx := c.Request().Context()
	company, err := h.Auth.Company(ctx, demoBearer(c))
	if err != nil {
		return connectionError(c, err)
	}
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil || len(c.Param("connection_id")) != 36 {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide a valid connection UUID.")
	}
	provider, err := h.Providers.ConnectionProvider(ctx, company.ID, id.String())
	if err != nil {
		return connectionError(c, err)
	}
	if provider == "line" {
		entry, err := h.Line.Test(ctx, company.ID, id.String())
		return writeConnection(c, http.StatusOK, entry, err)
	}
	if provider == "gmail" {
		if h.Google == nil {
			return googleOAuthError(c, services.ErrGmailConnection)
		}
		entry, err := h.Google.TestGmail(ctx, company.ID, id.String())
		if err != nil && !errors.Is(err, repositories.ErrConnectionNotFound) {
			return googleOAuthError(c, err)
		}
		return writeConnection(c, http.StatusOK, entry, err)
	}
	entry, err := h.Service.Test(ctx, company.ID, id.String())
	return writeConnection(c, http.StatusOK, entry, err)
}

func (h Connections) Revoke(c echo.Context) error {
	ctx := c.Request().Context()
	company, err := h.Auth.RecoveryCompany(ctx, demoBearer(c))
	if err != nil {
		return connectionError(c, err)
	}
	id, err := uuid.Parse(c.Param("connection_id"))
	if err != nil || len(c.Param("connection_id")) != 36 {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide a valid connection UUID.")
	}
	provider, err := h.Providers.ConnectionProvider(ctx, company.ID, id.String())
	if err != nil {
		return connectionError(c, err)
	}
	if provider == "google" && h.Google != nil {
		if err := h.Google.Revoke(ctx, company.ID, id.String()); err != nil {
			return googleOAuthError(c, err)
		}
	} else if err := h.Service.Revoke(ctx, company.ID, id.String()); err != nil {
		return connectionError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}

func connectionPageValue(value string, fallback, max int) (int, bool) {
	if value == "" {
		return fallback, true
	}
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= 1 && n <= max
}

func writeConnection(c echo.Context, status int, entry services.Connection, err error) error {
	if err != nil {
		return connectionError(c, err)
	}
	return c.JSON(status, map[string]any{"success": true, "data": entry})
}

func connectionError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, services.ErrConnectionInput), errors.Is(err, services.ErrLinePayload):
		return demoError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, repositories.ErrConnectionNotFound):
		return demoError(c, http.StatusNotFound, "CONNECTION_NOT_FOUND", err.Error())
	case errors.Is(err, repositories.ErrConnectionChanged), errors.Is(err, repositories.ErrConnectionRequestConflict):
		return demoError(c, http.StatusConflict, "CONNECTION_CONFLICT", err.Error())
	case errors.Is(err, services.ErrConnectionUnavailable), errors.Is(err, services.ErrLineUnavailable):
		return demoError(c, http.StatusBadGateway, "PROVIDER_UNAVAILABLE", err.Error())
	case errors.Is(err, repositories.ErrAgentEntitlement):
		return demoServiceError(c, services.ErrDemoForbidden)
	default:
		return demoServiceError(c, err)
	}
}
