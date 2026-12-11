package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"flow-ai-workforce/backend/internal/repositories"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const DemoTokenLifetime = 15 * time.Minute
const demoIssuer = "flow-workforce-demo"

var (
	ErrDemoUnauthorized = errors.New("invalid demo credentials or session")
	ErrDemoForbidden    = errors.New("this company has no active demo entitlement")
)

type DemoMemberStore interface {
	ByEmail(context.Context, string) (repositories.DemoMember, error)
	ByID(context.Context, string) (repositories.DemoMember, error)
}

type DemoAuth struct {
	store       DemoMemberStore
	key         []byte
	fixtureHash []byte
}

func NewDemoAuth(store DemoMemberStore, key, fixtureHash []byte) *DemoAuth {
	return &DemoAuth{store: store, key: key, fixtureHash: fixtureHash}
}

func (s *DemoAuth) Login(ctx context.Context, email, password string) (string, error) {
	member, err := s.store.ByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if errors.Is(err, repositories.ErrDemoMemberNotFound) {
		_ = bcrypt.CompareHashAndPassword(s.fixtureHash, []byte(password))
		return "", ErrDemoUnauthorized
	}
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(member.PasswordHash), []byte(password)) != nil || !member.Active {
		return "", ErrDemoUnauthorized
	}
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Issuer: demoIssuer, Subject: member.ID,
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(DemoTokenLifetime)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.key)
}

func (s *DemoAuth) Company(ctx context.Context, bearer string) (repositories.DemoCompany, error) {
	return s.company(ctx, bearer, true)
}

func (s *DemoAuth) RecoveryCompany(ctx context.Context, bearer string) (repositories.DemoCompany, error) {
	return s.company(ctx, bearer, false)
}

func (s *DemoAuth) company(ctx context.Context, bearer string, requireEntitlement bool) (repositories.DemoCompany, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(bearer, &claims, func(*jwt.Token) (any, error) { return s.key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(demoIssuer), jwt.WithExpirationRequired())
	if err != nil || claims.Subject == "" {
		return repositories.DemoCompany{}, ErrDemoUnauthorized
	}
	member, err := s.store.ByID(ctx, claims.Subject)
	switch {
	case errors.Is(err, repositories.ErrDemoMemberNotFound):
		return repositories.DemoCompany{}, ErrDemoUnauthorized
	case err != nil:
		return repositories.DemoCompany{}, err
	case !member.Active:
		return repositories.DemoCompany{}, ErrDemoUnauthorized
	case requireEntitlement && !member.Entitled:
		return repositories.DemoCompany{}, ErrDemoForbidden
	}
	return member.Company, nil
}
