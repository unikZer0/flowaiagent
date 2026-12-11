package handlers

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"flow-ai-workforce/backend/internal/repositories"
	"flow-ai-workforce/backend/internal/services"

	"github.com/labstack/echo/v4"
	"golang.org/x/crypto/bcrypt"
)

type demoStore struct{ member repositories.DemoMember }

func (s *demoStore) ByEmail(_ context.Context, email string) (repositories.DemoMember, error) {
	if email != "demo@example.invalid" {
		return repositories.DemoMember{}, repositories.ErrDemoMemberNotFound
	}
	return s.member, nil
}

func (s *demoStore) ByID(_ context.Context, id string) (repositories.DemoMember, error) {
	if id != s.member.ID {
		return repositories.DemoMember{}, repositories.ErrDemoMemberNotFound
	}
	return s.member, nil
}

func TestDemoSignIn(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("fixture-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	store := &demoStore{member: repositories.DemoMember{
		ID: "member", Active: true, Entitled: true, PasswordHash: string(hash),
		Company: repositories.DemoCompany{ID: "company", Name: "Fixture Co", Timezone: "Asia/Bangkok"},
	}}
	auth := services.NewDemoAuth(store, []byte(strings.Repeat("k", 32)), hash)
	newApp := func() *echo.Echo {
		app := echo.New()
		app.POST("/api/v1/auth/login", DemoLogin(auth))
		app.GET("/api/v1/companies/current", CurrentCompany(auth))
		return app
	}
	login := func(app *echo.Echo, password string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1/auth/login",
			strings.NewReader(`{"email":"demo@example.invalid","password":"`+password+`"}`))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		app.ServeHTTP(res, req)
		return res
	}
	if bad := login(newApp(), "incorrect-password"); bad.Code != 401 {
		t.Fatalf("invalid login returned %d", bad.Code)
	}
	app := newApp()
	good := login(app, "fixture-password")
	var body struct {
		Data struct {
			Token   string `json:"access_token"`
			Expires int    `json:"expires_in"`
		} `json:"data"`
	}
	if err := json.Unmarshal(good.Body.Bytes(), &body); err != nil || good.Code != 200 ||
		good.Header().Get("Cache-Control") != "no-store" || body.Data.Token == "" || body.Data.Expires != 900 {
		t.Fatalf("successful login did not issue a 15-minute non-cacheable token (status %d)", good.Code)
	}
	if throttled := login(app, "fixture-password"); throttled.Code != 429 {
		t.Fatalf("rapid retry returned %d", throttled.Code)
	}
	company := func(token string) int {
		req := httptest.NewRequest("GET", "/api/v1/companies/current", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		app.ServeHTTP(res, req)
		return res.Code
	}
	if company("") != 401 || company("invalid") != 401 || company(body.Data.Token) != 200 {
		t.Fatal("company access did not enforce token validity")
	}
	store.member.Entitled = false
	if company(body.Data.Token) != 403 {
		t.Fatal("the company remained accessible after entitlement was revoked")
	}
	store.member.Active = false
	if company(body.Data.Token) != 401 {
		t.Fatal("the session remained valid after the member was disabled")
	}
}
