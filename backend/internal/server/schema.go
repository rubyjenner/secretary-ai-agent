package server

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EnsureSchema applies small additive changes that code depends on, so that deploying the code
// to an existing database never fails with "column does not exist". Each statement is idempotent
// (the same SQL lives in migrations/ for a fresh database).
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `ALTER TABLE members ADD COLUMN IF NOT EXISTS is_admin boolean NOT NULL DEFAULT false`)
	return err
}
