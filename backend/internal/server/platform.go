package server

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"secretary-ai-agent/backend/internal/secrets"
)

// Platform admin handlers (us / partner). TODO(auth): requirePlatform is dev-only for now.

type clientRow struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Owner     *string   `json:"owner"`
	Members   *int      `json:"members"`
	Package   *string   `json:"package"`
	Status    string    `json:"status"`
	BasicID   *string   `json:"basic_id"`
	CreatedAt time.Time `json:"created_at"`
}

// whereClause must be a constant fragment written in this file (never user input).
func (s *Server) queryClients(ctx context.Context, whereClause string) ([]clientRow, error) {
	rows, err := s.db.Query(ctx,
		`SELECT c.id::text, c.name, c.owner_name, c.expected_members, p.name, c.status, lc.basic_id, c.created_at
		   FROM clients c
		   LEFT JOIN packages p ON p.id = c.package_id
		   LEFT JOIN line_channels lc ON lc.client_id = c.id AND lc.kind = 'client' `+
			whereClause+` ORDER BY c.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []clientRow{}
	for rows.Next() {
		var r clientRow
		if err := rows.Scan(&r.ID, &r.Name, &r.Owner, &r.Members, &r.Package, &r.Status, &r.BasicID, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// listRequests: every request with its status, for the progress track.
func (s *Server) listRequests(c *fiber.Ctx) error {
	out, err := s.queryClients(c.Context(), "")
	if err != nil {
		return err
	}
	return c.JSON(out)
}

// listClients: clients that are live (their own LINE OA is attached).
func (s *Server) listClients(c *fiber.Ctx) error {
	out, err := s.queryClients(c.Context(), "WHERE c.status = 'ready'")
	if err != nil {
		return err
	}
	return c.JSON(out)
}

// attachChannel links a LINE OA that a person created for a paid client, and
// moves the client to "ready". This is the semi-automatic "create the OA" step:
// LINE has no public API we know of for creating an OA, so a person creates it
// (under the shared LINE Provider) and registers it here. TODO: confirm with the partner.
func (s *Server) attachChannel(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid client id")
	}
	var in struct {
		ChannelID     string `json:"channel_id"`
		ChannelSecret string `json:"channel_secret"`
		AccessToken   string `json:"access_token"`
		BasicID       string `json:"basic_id"`
	}
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	in.ChannelID = strings.TrimSpace(in.ChannelID)
	in.BasicID = strings.TrimSpace(in.BasicID)
	if in.ChannelID == "" || in.ChannelSecret == "" || in.AccessToken == "" || in.BasicID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "channel_id, channel_secret, access_token and basic_id are required")
	}
	if !strings.HasPrefix(in.BasicID, "@") {
		in.BasicID = "@" + in.BasicID
	}

	secretEnc, err := secrets.Encrypt(in.ChannelSecret)
	if err != nil {
		return err
	}
	tokenEnc, err := secrets.Encrypt(in.AccessToken)
	if err != nil {
		return err
	}

	ctx := c.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM clients WHERE id = $1 FOR UPDATE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "client not found")
	}
	if err != nil {
		return err
	}
	if status != "creating_oa" {
		return fiber.NewError(fiber.StatusConflict, "client is not waiting for a LINE OA")
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO line_channels (kind, client_id, channel_id, channel_secret_enc, access_token_enc, basic_id)
		 VALUES ('client', $1, $2, $3, $4, $5)`,
		id, in.ChannelID, secretEnc, tokenEnc, in.BasicID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fiber.NewError(fiber.StatusConflict, "channel already registered")
		}
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE clients SET status = 'ready', updated_at = now() WHERE id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_log (client_id, actor, action, target) VALUES ($1, 'platform_admin', 'oa_attached', $2)`,
		id, in.ChannelID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"status": "ready"})
}
