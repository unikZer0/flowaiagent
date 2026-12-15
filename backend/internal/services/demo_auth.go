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
	return s.issueToken(member.ID)
}

func (s *DemoAuth) issueToken(memberID string) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Issuer: demoIssuer, Subject: memberID,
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
	member, err := s.sessionMember(ctx, bearer, requireEntitlement)
	return member.Company, err
}

func (s *DemoAuth) sessionMember(ctx context.Context, bearer string, requireEntitlement bool) (repositories.DemoMember, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(bearer, &claims, func(*jwt.Token) (any, error) { return s.key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(demoIssuer), jwt.WithExpirationRequired())
	if err != nil || claims.Subject == "" {
		return repositories.DemoMember{}, ErrDemoUnauthorized
	}
	return s.activeMember(ctx, claims.Subject, requireEntitlement)
}

func (s *DemoAuth) activeMember(ctx context.Context, id string, requireEntitlement bool) (repositories.DemoMember, error) {
	member, err := s.store.ByID(ctx, id)
	switch {
	case errors.Is(err, repositories.ErrDemoMemberNotFound):
		return repositories.DemoMember{}, ErrDemoUnauthorized
	case err != nil:
		return repositories.DemoMember{}, err
	case !member.Active:
		return repositories.DemoMember{}, ErrDemoUnauthorized
	case requireEntitlement && !member.Entitled:
		return repositories.DemoMember{}, ErrDemoForbidden
	}
	return member, nil
}
