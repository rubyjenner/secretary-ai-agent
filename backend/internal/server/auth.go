package server

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"secretary-ai-agent/backend/internal/auth"
)

const (
	localClientID = "client_id"
	localAdminID  = "admin_id"
	sessionCookie = "session"
	sessionTTL    = 8 * time.Hour
)

// requireClient resolves which client (tenant) the request belongs to.
//
// TODO(auth, client side): replace with real login for client admins/members
// (LINE Login). The login must produce client_id and role; the caller must never
// choose its own client_id. The X-Client-ID header exists ONLY so the skeleton can be
// exercised locally and is refused outside APP_ENV=dev.
func (s *Server) requireClient(c *fiber.Ctx) error {
	if s.cfg.AppEnv != "dev" {
		return fiber.NewError(fiber.StatusUnauthorized, "authentication not implemented")
	}
	id, err := uuid.Parse(c.Get("X-Client-ID"))
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "missing or invalid X-Client-ID (dev only)")
	}
	c.Locals(localClientID, id)
	return c.Next()
}

// requirePlatform guards the platform admin API: a valid session cookie for an
// admin that still exists.
func (s *Server) requirePlatform(c *fiber.Ctx) error {
	token := c.Cookies(sessionCookie)
	if token == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	claims, err := auth.Verify(s.jwtKey, token, time.Now())
	if err != nil || claims.Role != "platform" {
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	if _, err := uuid.Parse(claims.Sub); err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	// Deleted admins lose access immediately instead of when the token expires.
	var exists bool
	if err := s.db.QueryRow(c.Context(),
		`SELECT EXISTS (SELECT 1 FROM platform_admins WHERE id = $1)`, claims.Sub).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	c.Locals(localAdminID, claims.Sub)
	return c.Next()
}

func clientID(c *fiber.Ctx) uuid.UUID {
	return c.Locals(localClientID).(uuid.UUID)
}
