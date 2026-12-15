package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"flow-ai-workforce/backend/internal/services"

	"github.com/labstack/echo/v4"
)

type signInProvider interface {
	Start(context.Context) (services.GoogleAuthorization, error)
	Callback(context.Context, string, string, string) (string, error)
	Exchange(context.Context, string) (services.OAuthSession, error)
	SecureCookie() bool
	ReturnURL(string) string
}

type OAuthSignIn struct {
	Service        signInProvider
	Provider       string
	CanonicalStart string
}

func (h OAuthSignIn) Start(c echo.Context) error {
	googleSignInHeaders(c)
	if h.Service == nil {
		return c.Redirect(http.StatusSeeOther, "/?login="+h.Provider+"_unavailable")
	}
	google, workspace := h.Service.(*services.GoogleSignIn)
	workspace = workspace && c.QueryParam("workspace") == "true"
	if h.CanonicalStart != "" {
		target, err := url.Parse(h.CanonicalStart)
		if err == nil && !strings.EqualFold(target.Host, c.Request().Host) {
			if workspace {
				return c.Redirect(http.StatusSeeOther, h.CanonicalStart+"?workspace=true")
			}
			return c.Redirect(http.StatusSeeOther, h.CanonicalStart)
		}
	}
	start := h.Service.Start
	if workspace {
		start = google.StartWorkspace
	}
	authorization, err := start(c.Request().Context())
	if err != nil {
		return c.Redirect(http.StatusSeeOther, h.Service.ReturnURL(h.Provider+"_failed"))
	}
	h.cookie(c, "login_"+authorization.State, authorization.Browser, int(services.GoogleOAuthStateTTL.Seconds()))
	return c.Redirect(http.StatusSeeOther, authorization.URL)
}

func (h OAuthSignIn) Callback(c echo.Context) error {
	googleSignInHeaders(c)
	if h.Service == nil {
		return c.Redirect(http.StatusSeeOther, "/?login="+h.Provider+"_unavailable")
	}
	state := c.QueryParam("state")
	if !services.ValidGoogleOAuthState(state) {
		return c.Redirect(http.StatusSeeOther, h.Service.ReturnURL(h.Provider+"_failed"))
	}
	name := "login_" + state
	cookie, err := c.Cookie(h.cookieName(name))
	if err != nil {
		return c.Redirect(http.StatusSeeOther, h.Service.ReturnURL(h.Provider+"_failed"))
	}
	h.cookie(c, name, "", -1)
	ticket, err := h.Service.Callback(c.Request().Context(), state, cookie.Value, c.QueryParam("code"))
	if err != nil {
		if h.Provider == "google" && (errors.Is(err, services.ErrGmailScope) || errors.Is(err, services.ErrGoogleScope) || errors.Is(err, services.ErrGmailDisabled)) {
			return c.Redirect(http.StatusSeeOther, h.Service.ReturnURL("google_workspace_failed"))
		}
		return c.Redirect(http.StatusSeeOther, h.Service.ReturnURL(h.Provider+"_failed"))
	}
	h.cookie(c, "ticket", ticket, int(services.GoogleSignInExchangeTTL.Seconds()))
	return c.Redirect(http.StatusSeeOther, h.Service.ReturnURL(h.Provider))
}

func (h OAuthSignIn) Exchange(c echo.Context) error {
	googleSignInHeaders(c)
	if h.Service == nil {
		return demoError(c, http.StatusServiceUnavailable, strings.ToUpper(h.Provider)+"_SIGNIN_UNAVAILABLE", "This sign-in provider is not configured.")
	}
	cookie, err := c.Cookie(h.cookieName("ticket"))
	if err != nil {
		return demoServiceError(c, services.ErrDemoUnauthorized)
	}
	h.cookie(c, "ticket", "", -1)
	session, err := h.Service.Exchange(c.Request().Context(), cookie.Value)
	if err != nil {
		return demoServiceError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": session})
}

func (h OAuthSignIn) cookieName(name string) string {
	return "flow_" + h.Provider + "_" + name
}

func (h OAuthSignIn) cookie(c echo.Context, name, value string, age int) {
	c.SetCookie(&http.Cookie{Name: h.cookieName(name), Value: value, Path: "/api/v1/auth/" + h.Provider + "/", MaxAge: age,
		SameSite: http.SameSiteLaxMode, Secure: h.Service.SecureCookie(), HttpOnly: true})
}

func googleSignInHeaders(c echo.Context) {
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().Header().Set("Referrer-Policy", "no-referrer")
}
