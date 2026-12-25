package server

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"secretary-ai-agent/backend/internal/auth"
)

const (
	localClientID    = "client_id"
	localClientOwner = "client_is_owner"
	localAdminID     = "admin_id"
	sessionCookie    = "session"
	sessionTTL       = 8 * time.Hour
)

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
