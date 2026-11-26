package server

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const localClientID = "client_id"

// requireClient resolves which client (tenant) the request belongs to.
//
// TODO(auth): replace with real login (LINE Login / email + JWT). The login
// must produce the client_id and role; the client must never be able to
// choose its own client_id. The X-Client-ID header below exists ONLY so the
// skeleton can be exercised locally and is refused outside APP_ENV=dev.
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

// requirePlatform guards the platform admin API. TODO(auth): same as above.
func (s *Server) requirePlatform(c *fiber.Ctx) error {
	if s.cfg.AppEnv != "dev" {
		return fiber.NewError(fiber.StatusUnauthorized, "authentication not implemented")
	}
	return c.Next()
}

func clientID(c *fiber.Ctx) uuid.UUID {
	return c.Locals(localClientID).(uuid.UUID)
}
