package secrets

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EncryptExistingChannels encrypts any LINE credentials that were stored as plain
// text (for example rows inserted by hand during setup). It is idempotent and runs
// at startup, so values that are already encrypted are left untouched.
func EncryptExistingChannels(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx,
		`SELECT id::text, channel_secret_enc, access_token_enc FROM line_channels
		  WHERE channel_secret_enc NOT LIKE 'v1:%' OR access_token_enc NOT LIKE 'v1:%'`)
	if err != nil {
		return err
	}
	type row struct{ id, secret, token string }
	var todo []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.secret, &r.token); err != nil {
			rows.Close()
			return err
		}
		todo = append(todo, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, r := range todo {
		secret, token := r.secret, r.token
		var err error
		if !IsEncrypted(secret) {
			if secret, err = Encrypt(secret); err != nil {
				return err
			}
		}
		if !IsEncrypted(token) {
			if token, err = Encrypt(token); err != nil {
				return err
			}
		}
		if _, err := pool.Exec(ctx,
			`UPDATE line_channels SET channel_secret_enc = $1, access_token_enc = $2 WHERE id = $3`,
			secret, token, r.id); err != nil {
			return err
		}
	}
	if len(todo) > 0 {
		log.Printf("secrets: encrypted LINE credentials for %d channel(s)", len(todo))
	}
	return nil
}
