package server

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"secretary-ai-agent/backend/internal/linebot"
	"secretary-ai-agent/backend/internal/secrets"
)

// installSecretaryMenu gives a client's secretary OA the 6-button Rich menu.
func (s *Server) installSecretaryMenu(ctx context.Context, clientID string) error {
	var enc string
	err := s.db.QueryRow(ctx,
		`SELECT access_token_enc FROM line_channels WHERE client_id = $1 AND kind = 'client' AND active ORDER BY created_at DESC LIMIT 1`,
		clientID).Scan(&enc)
	if err != nil {
		return err
	}
	token, err := secrets.Decrypt(enc)
	if err != nil {
		return err
	}
	_, err = linebot.InstallRichMenu(ctx, token, linebot.SecretaryMenuName, linebot.SecretaryButtons, linebot.SecretaryMenuImage())
	return err
}

// autoSecretaryMenu runs after a team member binds an OA. It must never fail the binding,
// so errors are only logged; the admin page has a "create menu again" button.
func (s *Server) autoSecretaryMenu(clientID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s.installSecretaryMenu(ctx, clientID); err != nil {
		log.Printf("richmenu auto-install for client %s: %v", clientID, err)
		return
	}
	s.auditPlatform(ctx, "richmenu_installed", clientID)
}

// installClientMenu: POST /api/platform/clients/:id/richmenu (retry button).
func (s *Server) installClientMenu(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid client id")
	}
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	if err := s.installSecretaryMenu(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ลูกค้ารายนี้ยังไม่ได้ผูก LINE OA")
		}
		log.Printf("richmenu install for client %s: %v", id, err)
		return fiber.NewError(fiber.StatusBadGateway, "สร้างเมนูที่ LINE ไม่สำเร็จ ตรวจว่า Channel access token ถูกต้อง แล้วลองใหม่")
	}
	s.auditPlatform(c.Context(), "richmenu_installed", id)
	return c.JSON(fiber.Map{"ok": true})
}
