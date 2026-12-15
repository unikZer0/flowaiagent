package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"flow-ai-workforce/backend/internal/repositories"
	"flow-ai-workforce/backend/internal/services"

	"github.com/labstack/echo/v4"
)

const googleStateCookiePrefix = "flow_google_oauth_"

type GoogleOAuth struct{ Service *services.GoogleOAuth }

func (h GoogleOAuth) Start(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	if h.Service == nil {
		return demoError(c, http.StatusServiceUnavailable, "GOOGLE_OAUTH_UNAVAILABLE", "Google OAuth is not configured for this demo.")
	}
	var input struct {
		Provider string `json:"provider"`
		Label    string `json:"label"`
		services.GoogleDriveSelection
	}
	if !readAgentJSON(c, &input) {
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", "Provide a Google connection label as JSON.")
	}
	origin := h.Service.CallbackOrigin()
	if (input.AgentID != "" || input.Provider == "gmail") && !strings.EqualFold(c.Request().Host, origin.Host) {
		return demoError(c, http.StatusBadRequest, "GOOGLE_OAUTH_ORIGIN", "Open "+origin.String()+" in this browser to connect Google Drive.")
	}
	authorization, err := h.Service.Start(c.Request().Context(), demoBearer(c), input.Provider, input.Label, input.GoogleDriveSelection)
	if err != nil {
		return googleOAuthError(c, err)
	}
	h.setCookie(c, authorization.State, authorization.Browser, int(services.GoogleOAuthStateTTL.Seconds()))
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": map[string]string{"authorization_url": authorization.URL}})
}

func (h GoogleOAuth) Callback(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().Header().Set("Referrer-Policy", "no-referrer")
	if h.Service == nil {
		return demoError(c, http.StatusServiceUnavailable, "GOOGLE_OAUTH_UNAVAILABLE", "Google OAuth is not configured for this demo.")
	}
	state := c.QueryParam("state")
	if !services.ValidGoogleOAuthState(state) {
		return googleOAuthError(c, services.ErrGoogleState)
	}
	cookie, err := c.Cookie(googleStateCookiePrefix + state)
	if err != nil {
		return googleOAuthError(c, services.ErrGoogleBrowser)
	}
	h.setCookie(c, state, "", -1)
	ok, err := h.Service.Callback(c.Request().Context(), c.Param("provider"), state,
		cookie.Value, c.QueryParam("code"), c.QueryParam("error") != "")
	if err != nil {
		return googleOAuthError(c, err)
	}
	return c.Redirect(http.StatusSeeOther, h.Service.ReturnURL(c.Param("provider"), ok))
}

func (h GoogleOAuth) setCookie(c echo.Context, state, value string, maxAge int) {
	c.SetCookie(&http.Cookie{Name: googleStateCookiePrefix + state, Value: value, Path: "/api/v1/connections/oauth/",
		MaxAge: maxAge, SameSite: http.SameSiteLaxMode, Secure: h.Service.SecureCookie(), HttpOnly: true})
}

func googleOAuthError(c echo.Context, err error) error {
	var folderAccess services.GoogleFolderAccess
	if errors.As(err, &folderAccess) {
		return c.JSON(http.StatusUnprocessableEntity, map[string]any{"success": false, "error": map[string]any{
			"code": "GOOGLE_ACCESS_REQUIRED", "message": err.Error(), "details": folderAccess,
		}})
	}
	switch {
	case errors.Is(err, services.ErrGoogleWorkerChanged):
		return demoError(c, http.StatusConflict, "AGENT_CHANGED", err.Error())
	case errors.Is(err, services.ErrGoogleInput), errors.Is(err, services.ErrGoogleDriveAccess):
		return demoError(c, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
	case errors.Is(err, services.ErrGoogleState):
		return demoError(c, http.StatusBadRequest, "INVALID_OAUTH_STATE", err.Error())
	case errors.Is(err, services.ErrGoogleBrowser):
		return demoError(c, http.StatusBadRequest, "GOOGLE_OAUTH_COOKIE_MISSING", err.Error())
	case errors.Is(err, services.ErrGoogleScope), errors.Is(err, services.ErrGmailConnection), errors.Is(err, services.ErrGmailScope), errors.Is(err, services.ErrGmailDisabled), errors.Is(err, services.ErrGoogleFolder),
		errors.Is(err, services.ErrGoogleInputFolder), errors.Is(err, services.ErrGoogleOutputFolder),
		errors.Is(err, services.ErrGoogleDriveDisabled):
		return demoError(c, http.StatusUnprocessableEntity, "GOOGLE_ACCESS_REQUIRED", err.Error())
	case errors.Is(err, repositories.ErrAgentEntitlement):
		return demoServiceError(c, services.ErrDemoForbidden)
	case errors.Is(err, context.DeadlineExceeded):
		return demoError(c, http.StatusGatewayTimeout, "GOOGLE_TIMEOUT", "Google did not respond in time.")
	case services.IsGoogleProviderError(err):
		return demoError(c, http.StatusBadGateway, "GOOGLE_PROVIDER_ERROR", "Google could not complete the request.")
	default:
		return demoServiceError(c, err)
	}
}
