package server

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"secretary-ai-agent/backend/internal/linebot"
)

// Storefront bot (LINE OA #1). The rich menu buttons send these words as text,
// so one keyword switch serves both the buttons and typed messages.
//
//   ข้อมูลบริการ | แพ็กเกจและค่าบริการ | ขอใช้บริการ | ชำระเงิน | สถานะและบริการของฉัน | ติดต่อทีมงาน

var codeRe = regexp.MustCompile(`^[A-Z0-9]{6}$`)

var statusLabels = map[string]string{
	"received":         "รับเรื่องแล้ว",
	"awaiting_payment": "รอชำระเงิน",
	"paid":             "ชำระเงินแล้ว",
	"creating_oa":      "กำลังตั้งค่า LINE OA เลขาให้",
	"ready":            "พร้อมใช้งาน",
	"rejected":         "ไม่สำเร็จ",
	"cancelled":        "ยกเลิกแล้ว",
}

func statusLabel(s string) string {
	if l, ok := statusLabels[s]; ok {
		return l
	}
	return s
}

// Draft wording: to be reviewed with the partner.
const (
	msgGreeting = "สวัสดีค่ะ ยินดีต้อนรับค่ะ ที่นี่คือช่องทางขอใช้บริการ \"เลขา AI ผ่าน LINE\"\nพิมพ์ \"ขอใช้บริการ\" หรือบอกแพ็กเกจที่สนใจได้เลย ใช้เวลาไม่กี่นาที หรือกดเมนูด้านล่างเพื่อดูข้อมูลและราคาค่ะ\nมีคำถามพิมพ์ถามได้เลย หรือกด \"ติดต่อทีมงาน\" ค่ะ"
	msgInfo     = "บริการเลขา AI คือผู้ช่วยใน LINE ที่ตอบคำถามซ้ำๆ ของทีมคุณ และช่วยเรื่องแคมเปญขาย การอบรม ใบสมัคร นัดหมาย และเอกสาร\n\nขั้นตอน: 1) ขอใช้บริการ 2) ชำระเงิน 3) ทีมงานตั้งค่า LINE OA เลขาให้เป็นของทีมคุณ แล้วคุณเชิญสมาชิกเข้ามาใช้\nข้อมูลของแต่ละทีมแยกจากกัน ไม่ปะปนกับรายอื่นค่ะ"
	msgRequest  = "พิมพ์ ขอใช้บริการ เพื่อสมัครในแชตนี้ได้เลยค่ะ (ตอบทีละข้อ ใช้เวลาไม่กี่นาที)\nหรือกรอกที่เว็บ: %s\nส่งเสร็จจะได้รหัสคำขอ 6 ตัวอักษร ส่งรหัสนั้นมาในแชตนี้เพื่อผูกกับ LINE นี้ค่ะ"
	msgFallback = "ขออภัยค่ะ ยังไม่แน่ใจว่าหมายถึงเรื่องไหน กดปุ่มด้านล่างได้เลย หรือพิมพ์ ติดต่อทีมงาน แล้วฝากข้อความไว้ ทีมงานจะตอบกลับในแชตนี้ค่ะ"
	msgNotFound = "ไม่พบรหัสคำขอนี้ค่ะ ตรวจสอบรหัส 6 ตัวอักษรอีกครั้ง หรือรหัสนี้ถูกผูกกับ LINE อื่นไปแล้ว"
	msgNoReq    = "ยังไม่พบคำขอของคุณค่ะ กด ขอใช้บริการ เพื่อเริ่มต้น หรือส่งรหัสคำขอ 6 ตัวอักษรที่ได้จากหน้าเว็บมาในแชตนี้"
	msgNoPay    = "ยังไม่มีคำขอที่รอชำระเงินค่ะ ถ้าเพิ่งขอใช้บริการ ให้ส่งรหัสคำขอมาในแชตนี้ก่อน"
)

func (s *Server) handleStorefront(token string, events []lineEvent) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	for _, ev := range events {
		if ev.ReplyToken == "" {
			continue
		}
		// In a group the bot stays silent, except for the one command that links the group to team alerts.
		if ev.Source.Type == "group" || ev.Source.Type == "room" {
			if reply := s.handleNotifyGroup(ctx, ev); reply != "" {
				if err := linebot.Reply(ctx, token, ev.ReplyToken, linebot.Text(reply)); err != nil {
					log.Printf("storefront group reply: %v", err)
				}
			}
			continue
		}
		var replies []linebot.Message
		switch {
		case ev.Type == "follow":
			replies = textMessages(msgGreeting)
		case ev.Type == "message" && ev.Message.Type == "text":
			replies = s.storefrontMessages(ctx, ev.Source.UserID, strings.TrimSpace(ev.Message.Text))
		case ev.Type == "message" && ev.Message.Type == "image":
			replies = s.storefrontSlip(ctx, token, ev.Source.UserID, ev.Message.ID)
		default:
			continue
		}
		if err := linebot.Reply(ctx, token, ev.ReplyToken, replies...); err != nil {
			log.Printf("storefront reply: %v", err)
		}
	}
}

func (s *Server) storefrontReply(ctx context.Context, userID, text string) []string {
	upper := strings.ToUpper(text)

	// While a case with the team is open, free text is part of that conversation.
	// A menu button or a request code still works as usual.
	if !exactMenus[text] && !codeRe.MatchString(upper) {
		if caseID, open := s.openCase(ctx, userID); open {
			return s.appendSupport(ctx, userID, caseID, text)
		}
	}
	// After pressing "ติดต่อทีมงาน", the next free-text message opens a case.
	if !exactMenus[text] && !codeRe.MatchString(upper) && s.inContactMode(ctx, userID) {
		return s.saveSupport(ctx, userID, text)
	}
	if exactMenus[text] && text != "ติดต่อทีมงาน" {
		s.clearMode(ctx, userID) // leaving contact mode
	}

	switch {
	case codeRe.MatchString(upper):
		return s.claimAndStatus(ctx, userID, upper)
	case strings.Contains(text, "ข้อมูลบริการ"):
		return []string{msgInfo}
	case strings.Contains(text, "แพ็กเกจ"), strings.Contains(text, "ค่าบริการ"):
		return s.packagesText(ctx)
	case strings.Contains(text, "ขอใช้บริการ"):
		return []string{fmt.Sprintf(msgRequest, s.cfg.PublicWebURL)}
	case strings.Contains(text, "โอนแล้ว"), strings.Contains(text, "โอนเงินแล้ว"):
		return s.paymentClaimed(ctx, userID)
	case strings.Contains(text, "ชำระเงิน"):
		return s.paymentText(ctx, userID)
	case strings.Contains(text, "สถานะ"):
		return s.statusText(ctx, userID)
	case strings.Contains(text, "ติดต่อทีมงาน"):
		return s.startContact(ctx, userID)
	}
	return []string{msgFallback}
}

// claimAndStatus links a request (by its code) to the LINE account that sent it.
// TODO(security): the code is the only proof of ownership; replace with LINE Login on the web form.
func (s *Server) claimAndStatus(ctx context.Context, userID, code string) []string {
	var name, status string
	err := s.db.QueryRow(ctx,
		`UPDATE clients SET owner_line_user_id = $1, updated_at = now()
		  WHERE request_code = $2 AND (owner_line_user_id IS NULL OR owner_line_user_id = $1)
		  RETURNING name, status`, userID, code).Scan(&name, &status)
	if err != nil {
		return []string{msgNotFound}
	}
	return []string{fmt.Sprintf("ผูกคำขอ \"%s\" กับ LINE นี้แล้วค่ะ\nสถานะ: %s", name, statusLabel(status))}
}

func (s *Server) packagesText(ctx context.Context) []string {
	rows, err := s.db.Query(ctx,
		`SELECT name, description, price_satang, max_members FROM packages WHERE active ORDER BY sort, price_satang`)
	if err != nil {
		log.Printf("packages: %v", err)
		return []string{"ขออภัยค่ะ ระบบขัดข้องชั่วคราว ลองใหม่อีกครั้งนะคะ"}
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var name, desc string
		var price int64
		var maxMembers *int
		if err := rows.Scan(&name, &desc, &price, &maxMembers); err != nil {
			continue
		}
		line := fmt.Sprintf("• %s — %.0f บาท", name, float64(price)/100)
		if maxMembers != nil {
			line += fmt.Sprintf(" (สูงสุด %d คน)", *maxMembers)
		}
		if desc != "" {
			line += "\n  " + desc
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return []string{"ยังไม่มีแพ็กเกจที่เปิดให้บริการค่ะ"}
	}
	return []string{"แพ็กเกจและค่าบริการ\n" + strings.Join(lines, "\n")}
}

func (s *Server) paymentText(ctx context.Context, userID string) []string {
	var name, status, payStatus string
	var code *string
	var amount int64
	err := s.db.QueryRow(ctx,
		`SELECT c.name, c.status, COALESCE(p.price_satang, 0), c.request_code,
		        COALESCE((SELECT pay.status FROM payments pay WHERE pay.client_id = c.id ORDER BY pay.created_at DESC LIMIT 1), '')
		   FROM clients c LEFT JOIN packages p ON p.id = c.package_id
		  WHERE c.owner_line_user_id = $1
		  ORDER BY (c.status = 'awaiting_payment') DESC, c.created_at DESC LIMIT 1`,
		userID).Scan(&name, &status, &amount, &code, &payStatus)
	if err != nil {
		return []string{msgNoPay}
	}
	if payStatus == "verifying" {
		return []string{fmt.Sprintf("คำขอ \"%s\" ได้รับสลิปแล้วค่ะ ทีมงานกำลังตรวจสอบยอดและตั้งค่า LINE OA ให้ไปพร้อมกัน\nสถานะตอนนี้: %s", name, statusLabel(status))}
	}
	if payStatus != "pending" {
		// Already paid (or finished): say where the request is rather than "nothing to pay".
		return []string{fmt.Sprintf("คำขอ \"%s\" ชำระเงินเรียบร้อยแล้ว ไม่ต้องชำระเพิ่มค่ะ\nสถานะตอนนี้: %s", name, statusLabel(status))}
	}
	if code == nil || s.getPaymentSettings(ctx).PromptPayID == "" {
		return []string{fmt.Sprintf("คำขอ \"%s\" ยอดชำระ %.0f บาท\nช่องทางชำระเงินกำลังเตรียมค่ะ", name, float64(amount)/100)}
	}
	return []string{fmt.Sprintf("คำขอ \"%s\" ยอดชำระ %.0f บาท\nสแกนจ่ายด้วย PromptPay ที่หน้านี้ได้เลยค่ะ:\n%s/#pay=%s\nโอนแล้วแนบสลิปที่หน้านี้ ทีมงานจะตรวจสอบและยืนยันให้ แล้วแจ้งกลับค่ะ", name, float64(amount)/100, s.cfg.PublicWebURL, *code)}
}

func (s *Server) statusText(ctx context.Context, userID string) []string {
	rows, err := s.db.Query(ctx,
		`SELECT c.name, c.status, lc.basic_id
		   FROM clients c
		   LEFT JOIN line_channels lc ON lc.client_id = c.id AND lc.kind = 'client'
		  WHERE c.owner_line_user_id = $1
		  ORDER BY c.created_at DESC LIMIT 5`, userID)
	if err != nil {
		log.Printf("status: %v", err)
		return []string{"ขออภัยค่ะ ระบบขัดข้องชั่วคราว ลองใหม่อีกครั้งนะคะ"}
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var name, status string
		var basicID *string
		if err := rows.Scan(&name, &status, &basicID); err != nil {
			continue
		}
		line := fmt.Sprintf("• %s: %s", name, statusLabel(status))
		if status == "ready" && basicID != nil {
			line += "\n  เพิ่มเพื่อน LINE OA เลขา: https://line.me/R/ti/p/" + *basicID
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return []string{msgNoReq}
	}
	return []string{strings.Join(lines, "\n")}
}

// paymentClaimed: the customer says they paid. A plain PromptPay QR gives no callback, so this
// only alerts the team to check the bank account; it never marks anything as paid.
func (s *Server) paymentClaimed(ctx context.Context, userID string) []string {
	var name, status string
	var code *string
	err := s.db.QueryRow(ctx,
		`SELECT name, status, request_code FROM clients
		  WHERE owner_line_user_id = $1
		  ORDER BY (status = 'awaiting_payment') DESC, created_at DESC LIMIT 1`, userID).Scan(&name, &status, &code)
	if err != nil {
		return []string{msgNoPay}
	}
	if status != "awaiting_payment" {
		return []string{fmt.Sprintf("คำขอ \"%s\" ชำระเงินเรียบร้อยแล้ว ไม่ต้องชำระเพิ่มค่ะ\nสถานะตอนนี้: %s", name, statusLabel(status))}
	}
	c := ""
	if code != nil {
		c = *code
	}
	go s.notifyTeam(fmt.Sprintf("ลูกค้าแจ้งว่าโอนเงินแล้ว: %s (รหัส %s)\nตรวจยอดในแอปธนาคาร แล้วกดยืนยันที่ %s ส่วนกลาง > การชำระเงิน", name, c, s.cfg.PublicWebURL))
	return []string{"รับแจ้งแล้วค่ะ ทีมงานจะตรวจสอบยอดและยืนยันให้ เสร็จแล้วจะแจ้งในแชทนี้ค่ะ"}
}
