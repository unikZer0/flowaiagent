package repositories

import (
	"context"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed 001_demo_auth.sql
var demoAuthSchema string

type DemoMember struct {
	ID, PasswordHash string
	Active, Entitled bool
	Company          DemoCompany
}

type DemoCompany struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
}

type DemoAuth struct {
	DB    *pgxpool.Pool
	Email string
}

func (r DemoAuth) Provision(ctx context.Context, email, hash, company, timezone string, entitled bool) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(38031801)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, demoAuthSchema); err != nil {
			return err
		}
		var companyID string
		err := tx.QueryRow(ctx, "SELECT company_id FROM demo_members WHERE email = $1", email).Scan(&companyID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, "INSERT INTO demo_companies (name, timezone, entitled) VALUES ($1, $2, $3) RETURNING id",
				company, timezone, entitled).Scan(&companyID)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "INSERT INTO demo_members (email, password_hash, company_id) VALUES ($1, $2, $3)", email, hash, companyID)
			return err
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE demo_companies SET name = $1, timezone = $2, entitled = $3 WHERE id = $4",
			company, timezone, entitled, companyID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE demo_members SET password_hash = $1 WHERE email = $2", hash, email)
		return err
	})
}

const demoMemberQuery = `SELECT m.id, m.password_hash, m.active, c.entitled, c.id, c.name, c.timezone
FROM demo_members m JOIN demo_companies c ON c.id = m.company_id`

var ErrDemoMemberNotFound = errors.New("demo member not found")

func (r DemoAuth) ByEmail(ctx context.Context, email string) (DemoMember, error) {
	if email != r.Email {
		return DemoMember{}, ErrDemoMemberNotFound
	}
	return scanDemoMember(r.DB.QueryRow(ctx, demoMemberQuery+" WHERE m.email = $1", email))
}

func (r DemoAuth) ByID(ctx context.Context, id string) (DemoMember, error) {
	return scanDemoMember(r.DB.QueryRow(ctx, demoMemberQuery+" WHERE m.id = $1 AND (m.email = $2 OR EXISTS (SELECT 1 FROM demo_line_identities WHERE member_id = m.id))", id, r.Email))
}

func (r DemoAuth) ProvisionLineIdentity(ctx context.Context, channel, subject, timezone string, entitled bool) (DemoMember, error) {
	var member DemoMember
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "flow:line-identity:"+channel+":"+subject); err != nil {
			return err
		}
		var id string
		err := tx.QueryRow(ctx, "SELECT member_id FROM demo_line_identities WHERE channel_id=$1 AND line_subject=$2", channel, subject).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			var company string
			if err := tx.QueryRow(ctx, "INSERT INTO demo_companies (name,timezone,entitled) VALUES ('My Flow Workspace',$1,$2) RETURNING id", timezone, entitled).Scan(&company); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, "INSERT INTO demo_members (password_hash,company_id) VALUES ('',$1) RETURNING id", company).Scan(&id); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "INSERT INTO demo_line_identities (channel_id,line_subject,member_id) VALUES ($1,$2,$3)", channel, subject, id)
		}
		if err != nil {
			return err
		}
		member, err = scanDemoMember(tx.QueryRow(ctx, demoMemberQuery+" WHERE m.id=$1", id))
		return err
	})
	return member, err
}

func scanDemoMember(row pgx.Row) (DemoMember, error) {
	var member DemoMember
	err := row.Scan(&member.ID, &member.PasswordHash, &member.Active, &member.Entitled,
		&member.Company.ID, &member.Company.Name, &member.Company.Timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrDemoMemberNotFound
	}
	return member, err
}
