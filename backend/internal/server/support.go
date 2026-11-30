package server

import (
	"context"
	"log"
)

// "ติดต่อทีมงาน" flow: the button puts the user in "contact" mode for 10 minutes; their next
// free-text message is saved for the team (shown on the platform page, answered by push).

const (
	msgContactStart = "พิมพ์ข้อความที่ต้องการแจ้งทีมงานได้เลยค่ะ (ส่งได้ภายใน 10 นาที) ทีมงานจะตอบกลับในแชตนี้"
	msgContactSaved = "รับเรื่องแล้วค่ะ ทีมงานจะตอบกลับในแชตนี้เร็วๆ นี้"
	msgContactLimit = "คุณส่งข้อความถึงทีมงานหลายครั้งแล้วในชั่วโมงนี้ค่ะ รอทีมงานตอบกลับก่อนนะคะ"
	msgTryAgain     = "ขออภัยค่ะ ระบบขัดข้องชั่วคราว ลองใหม่อีกครั้งนะคะ"
	msgPaid         = "ได้รับการชำระเงินแล้วค่ะ ขณะนี้ทีมงานกำลังตั้งค่า LINE OA เลขาให้ เมื่อพร้อมแล้วจะแจ้งในแชตนี้อีกครั้งค่ะ"
	msgReady        = "LINE OA เลขาของคุณพร้อมใช้งานแล้วค่ะ\nเพิ่มเพื่อนได้ที่ https://line.me/R/ti/p/%s"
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

	_, err := s.db.Exec(ctx,
		`INSERT INTO support_messages (line_user_id, client_id, text)
		 VALUES ($1, (SELECT id FROM clients WHERE owner_line_user_id = $1 ORDER BY created_at DESC LIMIT 1), $2)`,
		userID, text)
	if err != nil {
		log.Printf("save support: %v", err)
		return []string{msgTryAgain}
	}
	return []string{msgContactSaved}
}
