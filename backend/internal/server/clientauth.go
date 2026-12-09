package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"secretary-ai-agent/backend/internal/auth"
)

// Client-side web login. The owner of a client types "เข้าเว็บ" in the client's own
// secretary OA. LINE has already verified who is writing (signature + userId), so the bot
// can hand out a single-use link without a separate LINE Login channel:
//
//	OA chat -> link (token in the #fragment, 10 min, once) -> POST /api/client-auth/redeem
//	        -> HttpOnly session cookie bound to that client_id.
//
// The client_id in the session comes from the channel the owner wrote to, never from the browser.

const (
	clientCookie         = "client_session"
	clientRole           = "client_admin"
	loginLinkTTL         = 10 * time.Minute
	maxLoginLinksPerHour = 5

	msgSecLoginLink = "ลิงก์เข้าเว็บจัดการเลขา AI (ใช้ได้ครั้งเดียว หมดอายุใน 10 นาที อย่าส่งต่อให้ใคร):\n%s"
	msgSecLoginMany = "ขอลิงก์เข้าเว็บได้ไม่เกิน %d ครั้งต่อชั่วโมงค่ะ ลองใหม่ภายหลังนะคะ"
)

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newLoginToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// createLoginLink is called by the secretary bot for the owner only.
func (s *Server) createLoginLink(ctx context.Context, clientID, userID string) []string {
	var recent int
	if err := s.db.QueryRow(ctx,
		`SELECT count(*) FROM login_links
		  WHERE client_id = $1 AND line_user_id = $2 AND created_at > now() - interval '1 hour'`,
		clientID, userID).Scan(&recent); err != nil {
		log.Printf("login link count: %v", err)
		return []string{msgSecError}
	}
	if recent >= maxLoginLinksPerHour {
		return []string{fmt.Sprintf(msgSecLoginMany, maxLoginLinksPerHour)}
	}

	token, err := newLoginToken()
	if err != nil {
		log.Printf("login token: %v", err)
		return []string{msgSecError}
	}
	// A new link replaces older unused ones.
	if _, err := s.db.Exec(ctx,
		`UPDATE login_links SET used_at = now() WHERE client_id = $1 AND line_user_id = $2 AND used_at IS NULL`,
		clientID, userID); err != nil {
		log.Printf("login link revoke: %v", err)
		return []string{msgSecError}
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO login_links (client_id, line_user_id, token_hash, expires_at) VALUES ($1, $2, $3, $4)`,
		clientID, userID, hashToken(token), time.Now().Add(loginLinkTTL)); err != nil {
		log.Printf("login link insert: %v", err)
		return []string{msgSecError}
	}
	// The token sits after '#', so browsers never send it to servers and it stays out of access logs.
	link := strings.TrimRight(s.cfg.PublicWebURL, "/") + "/#login=" + token
	return []string{fmt.Sprintf(msgSecLoginLink, link)}
}

// redeemLogin turns a valid, unused link token into a client session cookie.
func (s *Server) redeemLogin(c *fiber.Ctx) error {
	var in struct {
		Token string `json:"token"`
	}
	if err := c.BodyParser(&in); err != nil || len(in.Token) < 20 || len(in.Token) > 100 {
		return fiber.NewError(fiber.StatusBadRequest, "invalid token")
	}
	ctx := c.Context()

	// Mark used and read in one statement: two requests with the same token cannot both succeed.
	var clientID, userID string
	err := s.db.QueryRow(ctx,
		`UPDATE login_links SET used_at = now()
		  WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		  RETURNING client_id::text, line_user_id`, hashToken(in.Token)).Scan(&clientID, &userID)
	if errors.Is(err, pgx.ErrNoRows) {
		log.Printf("client login failed (bad/expired link) ip=%s", c.IP())
		return fiber.NewError(fiber.StatusUnauthorized, "ลิงก์ไม่ถูกต้อง หมดอายุ หรือถูกใช้ไปแล้ว พิมพ์ เข้าเว็บ ใน LINE เพื่อขอลิงก์ใหม่")
	}
	if err != nil {
		return err
	}

	// The person must still be the owner of this client.
	var name string
	err = s.db.QueryRow(ctx,
		`SELECT name FROM clients WHERE id = $1 AND owner_line_user_id = $2`, clientID, userID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusUnauthorized, "บัญชีนี้ไม่ใช่ผู้ดูแลของทีมนี้แล้ว")
	}
	if err != nil {
		return err
	}

	now := time.Now()
	token, err := auth.Sign(s.jwtKey, auth.Claims{
		Sub: clientID, Role: clientRole, Iat: now.Unix(), Exp: now.Add(sessionTTL).Unix(),
	})
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name:     clientCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HTTPOnly: true,
		SameSite: "Strict",
		Secure:   s.cfg.AppEnv != "dev",
	})
	s.auditClient(ctx, clientID, "client_login", "")
	return c.JSON(fiber.Map{"name": name, "role": clientRole})
}

func (s *Server) clientLogout(c *fiber.Ctx) error {
	c.Cookie(&fiber.Cookie{
		Name:     clientCookie,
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

// requireClient resolves the client (tenant) from the session cookie. The caller can never
// choose its own client_id.
func (s *Server) requireClient(c *fiber.Ctx) error {
	token := c.Cookies(clientCookie)
	if token == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	claims, err := auth.Verify(s.jwtKey, token, time.Now())
	if err != nil || claims.Role != clientRole {
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	id, err := uuid.Parse(claims.Sub)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	// A client that no longer exists loses access immediately.
	var exists bool
	if err := s.db.QueryRow(c.Context(), `SELECT EXISTS (SELECT 1 FROM clients WHERE id = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	c.Locals(localClientID, id)
	return c.Next()
}

func (s *Server) clientMe(c *fiber.Ctx) error {
	var name string
	if err := s.db.QueryRow(c.Context(), `SELECT name FROM clients WHERE id = $1`, clientID(c)).Scan(&name); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"name": name, "role": clientRole})
}

func (s *Server) auditClient(ctx context.Context, clientID, action, target string) {
	var t *string
	if target != "" {
		t = &target
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO audit_log (client_id, actor, action, target) VALUES ($1, 'client_admin', $2, $3)`,
		clientID, action, t); err != nil {
		log.Printf("audit log: %v", err)
	}
}
