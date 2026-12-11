package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
)

func Readiness(checks ...func(context.Context) error) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
		defer cancel()
		for _, check := range checks {
			if err := check(ctx); err != nil {
				return c.JSON(http.StatusServiceUnavailable, map[string]any{
					"success": false,
					"error": map[string]any{
						"code": "SERVICE_UNAVAILABLE", "message": "Storage is unavailable.", "details": nil,
					},
				})
			}
		}
		return c.JSON(http.StatusOK, map[string]any{"success": true, "data": map[string]string{"status": "ready"}})
	}
}
