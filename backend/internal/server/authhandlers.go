package server

import (
	"errors"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"secretary-ai-agent/backend/internal/auth"
)

// login signs a platform admin in. The session is a signed token in an HttpOnly,
// SameSite=Strict cookie (not readable by page scripts, not sent by other sites).
func (s *Server) login(c *fiber.Ctx) error {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&in); err != nil || in.Email == "" || in.Password == "" {
		return fiber.NewError(fiber.StatusBadRequest, "email and password are required")
	}
	if len(in.Password) > 200 {
		return fiber.NewError(fiber.StatusBadRequest, "invalid input")
	}

	ctx := c.Context()
	var id, email, hash string
	err := s.db.QueryRow(ctx,
		`SELECT id::text, email, password_hash FROM platform_admins WHERE lower(email) = lower($1)`,
		strings.TrimSpace(in.Email)).Scan(&id, &email, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		auth.BurnPasswordCheck(in.Password) // same timing as a real check
		log.Printf("login failed (unknown email) ip=%s", c.IP())
		return fiber.NewError(fiber.StatusUnauthorized, "อีเมลหรือรหัสผ่านไม่ถูกต้อง")
	}
	if err != nil {
		return err
	}
	if !auth.VerifyPassword(in.Password, hash) {
		log.Printf("login failed (bad password) ip=%s", c.IP())
		return fiber.NewError(fiber.StatusUnauthorized, "อีเมลหรือรหัสผ่านไม่ถูกต้อง")
	}

	now := time.Now()
	token, err := auth.Sign(s.jwtKey, auth.Claims{
		Sub: id, Role: "platform", Iat: now.Unix(), Exp: now.Add(sessionTTL).Unix(),
	})
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HTTPOnly: true,
		SameSite: "Strict",
		Secure:   s.cfg.AppEnv != "dev",
	})
	if _, err := s.db.Exec(ctx,
		`INSERT INTO audit_log (actor, action, target) VALUES ('platform_admin', 'login', $1)`, id); err != nil {
		log.Printf("audit log: %v", err)
	}
	return c.JSON(fiber.Map{"email": email, "role": "platform"})
}

func (s *Server) logout(c *fiber.Ctx) error {
	c.Cookie(&fiber.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HTTPOnly: true,
		SameSite: "Strict",
		Secure:   s.cfg.AppEnv != "dev",
	})
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) me(c *fiber.Ctx) error {
	id, _ := c.Locals(localAdminID).(string)
	var email string
	if err := s.db.QueryRow(c.Context(), `SELECT email FROM platform_admins WHERE id = $1`, id).Scan(&email); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"email": email, "role": "platform"})
}
