package server

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"secretary-ai-agent/backend/internal/linebot"
	"secretary-ai-agent/backend/internal/secrets"
)

var appStatusLabels = map[string]string{
	"received":  "รับเรื่อง",
	"reviewing": "กำลังตรวจ",
	"approved":  "ผ่าน",
	"rejected":  "ไม่ผ่าน",
}

// applicationStatusMessage is the text pushed to an applicant when the leader changes the status.
func applicationStatusMessage(kind, status, note string) string {
	label := applicationLabels[kind]
	if label == "" {
		label = "ใบสมัครของคุณ"
	}
	st := appStatusLabels[status]
	if st == "" {
		st = status
	}
	var b strings.Builder
	fmt.Fprintf(&b, "อัปเดตใบสมัครค่ะ\n%s\nสถานะ: %s", label, st)
	if note = strings.TrimSpace(note); note != "" {
		if r := []rune(note); len(r) > 300 {
			note = string(r[:300]) + "…"
		}
		b.WriteString("\nหมายเหตุ: " + note)
	}
	b.WriteString("\n\nดูสถานะทั้งหมดได้ที่เมนู Application")
	return b.String()
}

// clientBotToken is the access token of a client's secretary OA.
func (s *Server) clientBotToken(ctx context.Context, clientID string) (string, error) {
	var enc string
	err := s.db.QueryRow(ctx,
		`SELECT access_token_enc FROM line_channels WHERE client_id = $1 AND kind = 'client' AND active ORDER BY created_at DESC LIMIT 1`,
		clientID).Scan(&enc)
	if err != nil {
		return "", err
	}
	return secrets.Decrypt(enc)
}

// notifyApplicationStatus pushes the new status to the applicant. It runs in a goroutine and must
// never fail the status change. Push messages count toward the OA's monthly quota.
func (s *Server) notifyApplicationStatus(clientID, userID, kind, status, note string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	token, err := s.clientBotToken(ctx, clientID)
	if err != nil {
		log.Printf("application notify: token for client %s: %v", clientID, err)
		return
	}
	if err := linebot.PushText(ctx, token, userID, applicationStatusMessage(kind, status, note)); err != nil {
		log.Printf("application notify: push: %v", err)
	}
}

// listAppointmentRsvps: GET /api/client/appointments/:id/rsvps — who registered for one event.
// Only names and times; LINE user ids are not sent to the browser.
func (s *Server) listAppointmentRsvps(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid id")
	}
	rows, err := s.db.Query(c.Context(),
		`SELECT r.applicant_name, r.created_at
		   FROM appointment_rsvps r
		   JOIN appointment_events e ON e.id = r.event_id
		  WHERE e.client_id = $1 AND e.id = $2 AND r.status = 'registered'
		  ORDER BY r.created_at
		  LIMIT 1000`, clientID(c), id)
	if err != nil {
		return err
	}
	defer rows.Close()
	type person struct {
		Name      string    `json:"name"`
		CreatedAt time.Time `json:"created_at"`
	}
	out := []person{}
	for rows.Next() {
		var p person
		if err := rows.Scan(&p.Name, &p.CreatedAt); err != nil {
			return err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(out)
}
