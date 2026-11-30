package server

import (
	"context"
	"log"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"secretary-ai-agent/backend/internal/auth"
)

// BootstrapAdmin creates the first platform admin from BOOTSTRAP_ADMIN_EMAIL /
// BOOTSTRAP_ADMIN_PASSWORD, only when no admin exists yet. Once created, remove
// the password from .env.
func BootstrapAdmin(ctx context.Context, pool *pgxpool.Pool, email, password string) error {
	email = strings.TrimSpace(email)
	if email == "" && password == "" {
		return nil
	}
	if email == "" || password == "" {
		log.Printf("bootstrap admin: both BOOTSTRAP_ADMIN_EMAIL and BOOTSTRAP_ADMIN_PASSWORD are needed, skipping")
		return nil
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform_admins`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if err := auth.CheckPasswordStrength(password); err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO platform_admins (email, password_hash) VALUES ($1, $2)`, email, hash); err != nil {
		return err
	}
	log.Printf("bootstrap admin: created platform admin %s (remove BOOTSTRAP_ADMIN_PASSWORD from .env now)", email)
	return nil
}
