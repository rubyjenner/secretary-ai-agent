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

type lineEvent struct {
	Type       string `json:"type"`
	ReplyToken string `json:"replyToken"`
	Source     struct {
		Type    string `json:"type"` // "user", "group" or "room"
		UserID  string `json:"userId"`
		GroupID string `json:"groupId"`
		RoomID  string `json:"roomId"`
	} `json:"source"`
	Message struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"message"`
}

type lineEnvelope struct {
	Events []lineEvent `json:"events"`
}

// lineWebhook receives events for ONE LINE OA, identified by :channelId.
// It looks up that OA's secret, verifies X-Line-Signature, and answers 200
// quickly (LINE expects a fast response); replies are sent in the background.
func (s *Server) lineWebhook(c *fiber.Ctx) error {
	channelID := c.Params("channelId")
	body := c.Body()

	var kind, secretEnc, tokenEnc string
	var owner *string // client_id, NULL for the storefront OA
	err := s.db.QueryRow(c.Context(),
		`SELECT kind, channel_secret_enc, access_token_enc, client_id::text
		   FROM line_channels WHERE channel_id = $1 AND active`,
		channelID).Scan(&kind, &secretEnc, &tokenEnc, &owner)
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
	token, err := secrets.Decrypt(tokenEnc)
	if err != nil {
		return err
	}

	var env lineEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}

	switch kind {
	case "storefront":
		go s.handleStorefront(token, env.Events)
	case "client":
		if owner == nil {
			return fiber.NewError(fiber.StatusInternalServerError, "client channel without client_id")
		}
		go s.handleSecretary(*owner, token, env.Events)
	case "empinfo":
		go s.handleEmpInfo(token, env.Events)
	default:
		log.Printf("line webhook channel=%s kind=%s events=%d (unknown kind)", channelID, kind, len(env.Events))
	}
	return c.SendStatus(fiber.StatusOK)
}

func validSignature(body []byte, secret, signature string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}
