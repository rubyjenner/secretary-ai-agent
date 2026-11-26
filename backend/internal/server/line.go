package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"secretary-ai-agent/backend/internal/secrets"
)

type lineEnvelope struct {
	Events []json.RawMessage `json:"events"`
}

// lineWebhook receives events for ONE LINE OA, identified by :channelId.
// It looks up that OA's secret, verifies X-Line-Signature, and answers 200
// quickly (LINE expects a response within 2 seconds).
func (s *Server) lineWebhook(c *fiber.Ctx) error {
	channelID := c.Params("channelId")
	body := c.Body()

	var kind, secretEnc string
	var owner *string // client_id, NULL for the storefront OA
	err := s.db.QueryRow(c.Context(),
		`SELECT kind, channel_secret_enc, client_id::text FROM line_channels WHERE channel_id = $1 AND active`,
		channelID).Scan(&kind, &secretEnc, &owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "unknown channel")
	}
	if err != nil {
		return err
	}

	secret, err := secrets.Decrypt(secretEnc)
	if err != nil {
		return err
	}
	if !validSignature(body, secret, c.Get("X-Line-Signature")) {
		return fiber.NewError(fiber.StatusUnauthorized, "bad signature")
	}

	var env lineEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}

	// TODO(logic): dispatch by kind.
	//   kind == "storefront" -> OA #1 flow (info, request, status, payment)
	//   kind == "client"     -> secretary flow, scoped to the owner client:
	//                           invite code, rich menu a-f, Q&A matching
	log.Printf("line webhook channel=%s kind=%s events=%d", channelID, kind, len(env.Events))
	return c.SendStatus(fiber.StatusOK)
}

func validSignature(body []byte, secret, signature string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}
