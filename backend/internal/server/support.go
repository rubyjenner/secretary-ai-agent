package server

import (
	"context"
	"errors"
	"log"

	"github.com/jackc/pgx/v5"
)

// "ติดต่อทีมงาน" flow: the button puts the user in "contact" mode for 10 minutes; their next
// free-text message opens a case for the team (shown on the platform page, answered by push).
// While the case is open it is a conversation: whatever the user types next is added to it,
// until the team closes it.

const (
	msgContactStart = "พิมพ์ข้อความที่ต้องการแจ้งทีมงานได้เลยค่ะ (ส่งได้ภายใน 10 นาที) ทีมงานจะตอบกลับในแชตนี้"
	msgContactSaved = "รับเรื่องแล้วค่ะ ทีมงานจะตอบกลับในแชตนี้เร็วๆ นี้"
	msgContactOpen  = "ทีมงานกำลังดูเรื่องของคุณอยู่ค่ะ พิมพ์ข้อความเพิ่มเติมในแชตนี้ได้เลย"
	msgFollowSaved  = "รับข้อความเพิ่มแล้วค่ะ ทีมงานจะตอบกลับในแชตนี้"
	msgContactLimit = "คุณส่งข้อความถึงทีมงานหลายครั้งแล้วในชั่วโมงนี้ค่ะ รอทีมงานตอบกลับก่อนนะคะ"
	msgTryAgain     = "ขออภัยค่ะ ระบบขัดข้องชั่วคราว ลองใหม่อีกครั้งนะคะ"
	msgPaid         = "ได้รับการชำระเงินแล้วค่ะ ขณะนี้ทีมงานกำลังตั้งค่า LINE OA เลขาให้ เมื่อพร้อมแล้วจะแจ้งในแชตนี้อีกครั้งค่ะ"
	msgReady        = "LINE OA เลขาของคุณพร้อมใช้งานแล้วค่ะ\nเพิ่มเพื่อนได้ที่ https://line.me/R/ti/p/%s\n\nเพิ่มเพื่อนแล้วพิมพ์ \"เข้าเว็บ\" ในแชตเลขา เพื่อเปิดหน้าตั้งค่า (ใส่ Q&A แคมเปญ เอกสาร และเชิญสมาชิก)"
)

// Exact texts of the six rich menu buttons.
var exactMenus = map[string]bool{
	"ข้อมูลบริการ":         true,
	"แพ็กเกจและค่าบริการ":  true,
	"ขอใช้บริการ":          true,
	"ชำระเงิน":             true,
	"สถานะและบริการของฉัน": true,
	"ติดต่อทีมงาน":         true,
}

func (s *Server) inContactMode(ctx context.Context, userID string) bool {
	var on bool
	err := s.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM storefront_state WHERE line_user_id = $1 AND mode = 'contact' AND expires_at > now())`,
		userID).Scan(&on)
	if err != nil {
		log.Printf("contact mode: %v", err)
		return false
	}
	return on
}

func (s *Server) clearMode(ctx context.Context, userID string) {
	if _, err := s.db.Exec(ctx, `DELETE FROM storefront_state WHERE line_user_id = $1`, userID); err != nil {
		log.Printf("clear mode: %v", err)
	}
}

func (s *Server) startContact(ctx context.Context, userID string) []string {
	if _, open := s.openCase(ctx, userID); open {
		return []string{msgContactOpen}
	}
	_, err := s.db.Exec(ctx,
		`INSERT INTO storefront_state (line_user_id, mode, expires_at)
		 VALUES ($1, 'contact', now() + interval '10 minutes')
		 ON CONFLICT (line_user_id) DO UPDATE SET mode = 'contact', expires_at = now() + interval '10 minutes'`,
		userID)
	if err != nil {
		log.Printf("start contact: %v", err)
		return []string{msgTryAgain}
	}
	return []string{msgContactStart}
}

func (s *Server) saveSupport(ctx context.Context, userID, text string) []string {
	s.clearMode(ctx, userID)
	if r := []rune(text); len(r) > 1000 {
		text = string(r[:1000])
	}

	var recent int
	if err := s.db.QueryRow(ctx,
		`SELECT count(*) FROM support_messages WHERE line_user_id = $1 AND created_at > now() - interval '1 hour'`,
		userID).Scan(&recent); err != nil {
		log.Printf("support count: %v", err)
		return []string{msgTryAgain}
	}
	if recent >= 5 {
		return []string{msgContactLimit}
	}

	var id string
	err := s.db.QueryRow(ctx,
		`INSERT INTO support_messages (line_user_id, client_id, text)
		 VALUES ($1, (SELECT id FROM clients WHERE owner_line_user_id = $1 ORDER BY created_at DESC LIMIT 1), $2)
		 RETURNING id::text`,
		userID, text).Scan(&id)
	if err != nil {
		log.Printf("save support: %v", err)
		return []string{msgTryAgain}
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO support_events (support_id, sender, text) VALUES ($1, 'user', $2)`, id, text); err != nil {
		log.Printf("save support event: %v", err)
	}
	go s.notifyTeam("มีข้อความใหม่ถึงทีมงาน รอตอบ\nดูที่ " + s.cfg.PublicWebURL + " ส่วนกลาง > ข้อความถึงทีมงาน")
	return []string{msgContactSaved}
}

// openCase returns the user's open case, if any.
func (s *Server) openCase(ctx context.Context, userID string) (string, bool) {
	var id string
	err := s.db.QueryRow(ctx,
		`SELECT id::text FROM support_messages WHERE line_user_id = $1 AND status = 'open' ORDER BY created_at DESC LIMIT 1`,
		userID).Scan(&id)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("open case: %v", err)
		}
		return "", false
	}
	return id, true
}

// appendSupport adds a follow-up message to an open case. The user is told it arrived only
// when the team spoke last (so a burst of messages does not get a reply each).
func (s *Server) appendSupport(ctx context.Context, userID, caseID, text string) []string {
	if r := []rune(text); len(r) > 1000 {
		text = string(r[:1000])
	}
	var recent int
	if err := s.db.QueryRow(ctx,
		`SELECT count(*) FROM support_events e JOIN support_messages m ON m.id = e.support_id
		  WHERE m.line_user_id = $1 AND e.sender = 'user' AND e.created_at > now() - interval '1 hour'`,
		userID).Scan(&recent); err != nil {
		log.Printf("support count: %v", err)
		return []string{msgTryAgain}
	}
	if recent >= 20 {
		return []string{msgContactLimit}
	}

	var lastSender *string
	_ = s.db.QueryRow(ctx,
		`SELECT sender FROM support_events WHERE support_id = $1 ORDER BY created_at DESC LIMIT 1`, caseID).Scan(&lastSender)

	if _, err := s.db.Exec(ctx,
		`INSERT INTO support_events (support_id, sender, text) VALUES ($1, 'user', $2)`, caseID, text); err != nil {
		log.Printf("append support: %v", err)
		return []string{msgTryAgain}
	}
	if lastSender != nil && *lastSender == "team" {
		return []string{msgFollowSaved}
	}
	return nil
}
