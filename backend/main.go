package main

import (
	"context"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"flow-ai-workforce/backend/internal/handlers"
	"flow-ai-workforce/backend/internal/repositories"
	"flow-ai-workforce/backend/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	databaseURL := os.Getenv("DATABASE_URL")
	redisURL := os.Getenv("REDIS_URL")
	if databaseURL == "" || redisURL == "" {
		return errors.New("DATABASE_URL and REDIS_URL are required")
	}

	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return errors.New("DATABASE_URL is invalid")
	}
	defer db.Close()

	redisOptions, err := redis.ParseURL(redisURL)
	if err != nil {
		return errors.New("REDIS_URL is invalid")
	}
	cache := redis.NewClient(redisOptions)
	defer cache.Close()

	app := echo.New()
	app.HideBanner = true
	var workers sync.WaitGroup
	if err := configureDemoAuth(ctx, app, db, cache, &workers); err != nil {
		return err
	}
	defer func() {
		stop()
		workers.Wait()
	}()
	app.GET("/healthz", handlers.Readiness(db.Ping, func(ctx context.Context) error {
		return cache.Ping(ctx).Err()
	}))

	port := os.Getenv("HTTP_PORT")
	if port == "" {
		port = "8180"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           app,
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverResult := make(chan error, 1)
	go func() { serverResult <- server.ListenAndServe() }()

	select {
	case err := <-serverResult:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func configureDemoAuth(ctx context.Context, app *echo.Echo, db *pgxpool.Pool, cache *redis.Client, workers *sync.WaitGroup) error {
	if os.Getenv("DEMO_MODE") != "true" {
		return nil
	}
	switch os.Getenv("APP_ENV") {
	case "development", "demo":
	default:
		return errors.New("demo auth requires APP_ENV=development or APP_ENV=demo")
	}
	email := strings.ToLower(strings.TrimSpace(os.Getenv("DEMO_LOGIN_EMAIL")))
	password := os.Getenv("DEMO_LOGIN_PASSWORD")
	if email == "" && password == "" {
		return nil
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 || len(password) < 12 || len(password) > 72 {
		return errors.New("demo auth requires a valid DEMO_LOGIN_EMAIL and a 12–72 byte DEMO_LOGIN_PASSWORD")
	}
	key := os.Getenv("JWT_SIGNING_SECRET")
	if len(key) < 32 {
		return errors.New("demo auth requires a random JWT_SIGNING_SECRET of at least 32 bytes")
	}
	name := os.Getenv("DEMO_COMPANY_NAME")
	if name == "" || len(name) > 200 {
		return errors.New("demo auth requires DEMO_COMPANY_NAME (1–200 bytes)")
	}
	timezone := os.Getenv("APP_TIMEZONE")
	if _, err := time.LoadLocation(timezone); err != nil || timezone == "" {
		return errors.New("demo auth requires an IANA APP_TIMEZONE")
	}
	entitled := os.Getenv("DEMO_ENTITLEMENT_ACTIVE")
	if entitled != "true" && entitled != "false" {
		return errors.New("DEMO_ENTITLEMENT_ACTIVE must be true or false")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("could not prepare demo login credentials")
	}
	repository := repositories.DemoAuth{DB: db, Email: email}
	provisionCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := repository.Provision(provisionCtx, email, string(hash), name, timezone, entitled == "true"); err != nil {
		return errors.New("could not provision demo sign-in in PostgreSQL")
	}
	auth := services.NewDemoAuth(repository, []byte(key), hash)
	app.POST("/api/v1/auth/login", handlers.DemoLogin(auth))
	app.GET("/api/v1/companies/current", handlers.CurrentCompany(auth))
	googleSignIn := handlers.OAuthSignIn{Provider: "google"}
	var googleLogin *services.GoogleSignIn
	if allowed := strings.TrimSpace(os.Getenv("DEMO_GOOGLE_LOGIN_EMAIL")); allowed != "" {
		googleLogin, err = services.NewGoogleSignIn(auth, cache, services.GoogleConfig{
			ClientID: os.Getenv("GOOGLE_OAUTH_CLIENT_ID"), ClientSecret: os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET"),
			FrontendOrigin: os.Getenv("FRONTEND_BASE_URL"),
		}, allowed, email)
		if err != nil {
			return err
		}
		googleSignIn.Service = googleLogin
		googleSignIn.CanonicalStart = googleLogin.StartURL()
	}
	app.GET("/api/v1/auth/google/start", googleSignIn.Start)
	app.GET(services.GoogleSignInCallback, googleSignIn.Callback)
	app.POST("/api/v1/auth/google/exchange", googleSignIn.Exchange)
	lineSignIn := handlers.OAuthSignIn{Provider: "line"}
	lineID, lineSecret := strings.TrimSpace(os.Getenv("LINE_LOGIN_CHANNEL_ID")), strings.TrimSpace(os.Getenv("LINE_LOGIN_CHANNEL_SECRET"))
	if lineID != "" || lineSecret != "" {
		lineOrigin := strings.TrimSpace(os.Getenv("LINE_LOGIN_ORIGIN"))
		if lineOrigin == "" {
			lineOrigin = strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL"))
		}
		login, err := services.NewLineSignIn(auth, cache, repository, lineOrigin, lineID, lineSecret, timezone, entitled == "true")
		if err != nil {
			return err
		}
		lineSignIn.Service = login
		lineSignIn.CanonicalStart = login.StartURL()
	}
	app.GET("/api/v1/auth/line/start", lineSignIn.Start)
	app.GET(services.LineSignInCallback, lineSignIn.Callback)
	app.POST("/api/v1/auth/line/exchange", lineSignIn.Exchange)
	rawKey := os.Getenv("CREDENTIAL_ENCRYPTION_KEY_B64")
	if rawKey == "" {
		return nil
	}
	credentialKey, err := base64.StdEncoding.DecodeString(rawKey)
	if err != nil || len(credentialKey) != 32 {
		return errors.New("CREDENTIAL_ENCRYPTION_KEY_B64 must be standard Base64 of 32 bytes")
	}
	connections := repositories.DemoConnections{DB: db}
	model := strings.TrimSpace(os.Getenv("GEMINI_MODEL"))
	connectionService, err := services.NewDemoConnections(connections, credentialKey, model)
	defer clear(credentialKey)
	if err != nil {
		return err
	}
	if err := connections.Migrate(provisionCtx); err != nil {
		return errors.New("could not migrate demo connections in PostgreSQL")
	}
	agentQuota, err := strconv.Atoi(os.Getenv("DEMO_AGENT_QUOTA"))
	if err != nil || agentQuota < 1 {
		return errors.New("DEMO_AGENT_QUOTA must be a positive integer")
	}
	agents := repositories.DemoAgents{DB: db}
	if err := agents.Migrate(provisionCtx); err != nil {
		return errors.New("could not migrate demo agents in PostgreSQL")
	}
	var google *services.GoogleOAuth
	if os.Getenv("GOOGLE_DRIVE_DEMO_ALLOW_READONLY") == "true" {
		google, err = services.NewGoogleOAuth(auth, connections, cache, credentialKey, services.GoogleConfig{
			ClientID: os.Getenv("GOOGLE_OAUTH_CLIENT_ID"), ClientSecret: os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET"),
			RedirectURI: os.Getenv("GOOGLE_OAUTH_REDIRECT_URI"), FrontendOrigin: os.Getenv("FRONTEND_BASE_URL"),
			InputFolderID: os.Getenv("GOOGLE_DRIVE_INPUT_FOLDER_ID"), OutputFolderID: os.Getenv("GOOGLE_DRIVE_OUTPUT_FOLDER_ID"),
		})
		if err != nil {
			return err
		}
	}
	if googleLogin != nil {
		googleLogin.EnableWorkspace(google)
	}
	agentHandler := handlers.Agents{Auth: auth, Service: services.NewDemoAgents(agents, model, agentQuota, google != nil), Google: google}
	oauthHandler := handlers.GoogleOAuth{Service: google}

	app.POST("/api/v1/connections/oauth/start", oauthHandler.Start)
	app.GET("/api/v1/connections/oauth/:provider/callback", oauthHandler.Callback)

	app.GET("/api/v1/agents", agentHandler.List)
	app.POST("/api/v1/agents", agentHandler.Create)
	app.GET("/api/v1/agents/:agent_id", agentHandler.Get)
	app.PUT("/api/v1/agents/:agent_id", agentHandler.Update)
	app.PATCH("/api/v1/agents/:agent_id/activation", agentHandler.Activate)

	app.GET("/api/v1/tools", agentHandler.ListTools)
	executions := repositories.DemoExecutions{DB: db}
	if err := executions.Migrate(provisionCtx); err != nil {
		return errors.New("could not migrate demo chat executions in PostgreSQL")
	}
	chat := services.NewDemoChat(auth, executions, cache, agents, connectionService, google)
	if key := os.Getenv("ODOO_API_KEY"); strings.TrimSpace(key) != "" {
		owner, err := repository.ByEmail(provisionCtx, email)
		if err != nil {
			return errors.New("could not resolve the Odoo demo workspace owner")
		}
		if err := chat.EnableDemoOdoo(owner, os.Getenv("ODOO_BASE_URL"), os.Getenv("ODOO_DATABASE"), key); err != nil {
			return err
		}
	}
	lineStore := repositories.DemoLine{DB: db}
	if err := lineStore.Migrate(provisionCtx); err != nil {
		return errors.New("could not migrate LINE integration in PostgreSQL")
	}
	line := services.Line{Auth: auth, Store: lineStore, Chat: chat, Connections: connectionService, PublicOrigin: os.Getenv("PUBLIC_BASE_URL")}
	lineHandler := handlers.Line{Service: line}
	connectionHandler := handlers.Connections{Auth: auth, Service: connectionService, Google: google, Providers: connections, Line: line}
	app.GET("/api/v1/connections", connectionHandler.List)
	app.POST("/api/v1/connections", connectionHandler.Create)
	app.POST("/api/v1/connections/:connection_id/test", connectionHandler.Test)
	app.DELETE("/api/v1/connections/:connection_id", connectionHandler.Revoke)
	app.POST("/api/v1/line/connect", lineHandler.Connect)
	app.POST("/webhooks/line/:connection_id", lineHandler.Webhook)
	workers.Go(func() { line.Work(ctx) })
	chatHandler := handlers.Chat{Service: chat}
	app.POST("/api/v1/agents/:agent_id/messages", chatHandler.Submit)
	app.GET("/api/v1/executions/:execution_id", chatHandler.Get)
	app.GET("/api/v1/executions", chatHandler.ListExecutions)
	app.POST("/api/v1/executions/:execution_id/messages", chatHandler.FollowUp)
	app.POST("/api/v1/executions/:execution_id/cancel", chatHandler.Cancel)
	app.GET("/api/v1/tasks", chatHandler.ListTasks)
	app.POST("/api/v1/tasks", chatHandler.CreateTask)
	app.GET("/api/v1/tasks/:task_id", chatHandler.GetTask)
	app.PUT("/api/v1/tasks/:task_id", chatHandler.UpdateTask)
	app.POST("/api/v1/tasks/:task_id/transition", chatHandler.TransitionTask)
	app.POST("/api/v1/tasks/:task_id/runs", chatHandler.RunTask)
	app.GET("/api/v1/sessions/:session_id", chatHandler.GetSession)
	app.DELETE("/api/v1/sessions/:session_id", chatHandler.DeleteSession)
	app.GET("/api/v1/approvals", chatHandler.ListApprovals)
	app.GET("/api/v1/approvals/:approval_id", chatHandler.GmailApproval)
	app.POST("/api/v1/approvals/:approval_id/decision", chatHandler.DecideGmailApproval)
	workers.Go(func() { chat.Work(ctx) })
	workers.Go(func() { chat.ScheduleWork(ctx) })
	return nil
}
