package handlers

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"flow-ai-workforce/backend/internal/services"

	"github.com/labstack/echo/v4"
)

func DemoLogin(auth *services.DemoAuth) echo.HandlerFunc {
	// The demo has one configured account. Bound password checks across all clients.
	var attempts sync.Mutex
	var nextAttempt time.Time
	return func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		attempts.Lock()
		now := time.Now()
		limited := now.Before(nextAttempt)
		if !limited {
			nextAttempt = now.Add(time.Second)
		}
		attempts.Unlock()
		if limited {
			return demoError(c, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Try again in a moment.")
		}
		c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 4096)
		var input struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := c.Bind(&input); err != nil || strings.TrimSpace(input.Email) == "" || len(input.Email) > 254 ||
			len(input.Password) == 0 || len(input.Password) > 72 {
			return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Enter a valid email and password.")
		}
		token, err := auth.Login(c.Request().Context(), input.Email, input.Password)
		if err != nil {
			return demoServiceError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"success": true, "data": map[string]any{
			"access_token": token, "token_type": "Bearer", "expires_in": int(services.DemoTokenLifetime.Seconds()),
		}})
	}
}

func CurrentCompany(auth *services.DemoAuth) echo.HandlerFunc {
	return func(c echo.Context) error {
		company, err := auth.Company(c.Request().Context(), demoBearer(c))
		if err != nil {
			return demoServiceError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"success": true, "data": company})
	}
}

func demoBearer(c echo.Context) string {
	c.Response().Header().Set("Cache-Control", "no-store")
	scheme, token, ok := strings.Cut(c.Request().Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(token) > 4096 {
		return ""
	}
	return token
}

func demoServiceError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, services.ErrDemoUnauthorized):
		return demoError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid sign-in details or session.")
	case errors.Is(err, services.ErrDemoForbidden):
		return demoError(c, http.StatusForbidden, "DEMO_ENTITLEMENT_REQUIRED", err.Error())
	default:
		return demoError(c, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "Unable to complete the request.")
	}
}

func demoError(c echo.Context, status int, code, message string) error {
	return c.JSON(status, map[string]any{"success": false, "error": map[string]any{
		"code": code, "message": message, "details": nil,
	}})
}
