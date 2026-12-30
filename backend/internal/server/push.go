package server

import (
	"context"
	"errors"
	"log"
	"time"

	"secretary-ai-agent/backend/internal/linebot"
	"secretary-ai-agent/backend/internal/secrets"
)

func (s *Server) storefrontToken(ctx context.Context) (string, error) {
	var enc string
	err := s.db.QueryRow(ctx,
		`SELECT access_token_enc FROM line_channels WHERE kind = 'storefront' AND active ORDER BY created_at LIMIT 1`).Scan(&enc)
	if err != nil {
		return "", err
	}
	return secrets.Decrypt(enc)
}

// pushToUser sends a message from the storefront OA. The user must be a friend of the OA.
func (s *Server) pushToUser(ctx context.Context, lineUserID string, texts ...string) error {
	if lineUserID == "" {
		return errors.New("no LINE user id")
	}
	token, err := s.storefrontToken(ctx)
	if err != nil {
		return err
	}
	return linebot.PushText(ctx, token, lineUserID, texts...)
}

// notifyOwner tells the requester about a status change of their request. Run it in a
// goroutine: it must never slow down or fail the action that triggered it.
func (s *Server) notifyOwner(clientID string, texts ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var owner *string
	if err := s.db.QueryRow(ctx, `SELECT owner_line_user_id FROM clients WHERE id = $1`, clientID).Scan(&owner); err != nil {
		log.Printf("notify owner: %v", err)
		return
	}
	if owner == nil || *owner == "" {
		return // the requester never linked a LINE account (used the web form only)
	}
	if err := s.pushToUser(ctx, *owner, texts...); err != nil {
		log.Printf("notify owner: %v", err)
	}
}

// notifyTeam alerts the team members listed in TEAM_LINE_USER_IDS from the storefront OA.
// Run it in a goroutine. Keep the text short and free of personal data: it only says that
// something needs attention and where to look.
func (s *Server) notifyTeam(text string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ids := append([]string{}, s.cfg.TeamLineUserIDs...)
	if rows, err := s.db.Query(ctx, `SELECT group_id FROM team_notify_groups`); err != nil {
		log.Printf("notify team: groups: %v", err)
	} else {
		for rows.Next() {
			var g string
			if rows.Scan(&g) == nil {
				ids = append(ids, g)
			}
		}
		rows.Close()
	}
	for _, id := range ids {
		if err := s.pushToUser(ctx, id, text); err != nil {
			log.Printf("notify team: %v", err)
		}
	}
}
