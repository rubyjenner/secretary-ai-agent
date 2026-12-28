package server

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"secretary-ai-agent/backend/internal/linebot"
	"secretary-ai-agent/backend/internal/qamatch"
)

// Secretary bot: a client's OWN LINE OA (line_channels.kind = 'client').
// The tenant always comes from the channel the event arrived on (client_id),
// never from the message. Who may use it:
//   - the owner (clients.owner_line_user_id: the manager who requested the service)
//   - active members (members table), who join with an invite code the owner creates here.
//
// LINE user ids are the same across OAs under one LINE Provider, which is why all OAs
// must be created under the shared Provider: it lets the owner's id from the storefront
// OA be recognised here.
//
// Rich menu buttons send these words as text: Sales Campaign, Training, Application,
// Appointment, Documents, Q&A. All six menus now have their first working implementation.

const (
	inviteTTL        = 7 * 24 * time.Hour
	maxOpenInvites   = 20
	maxQuestionRunes = 500
	maxReplyRunes    = 4800 // LINE text messages are limited to 5000 characters
)

// No I, O, 0, 1: easy to misread when typed from a screenshot.
const inviteAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

var inviteRe = regexp.MustCompile(`^[A-HJ-NP-Z2-9]{8}$`)

// Draft wording: to be reviewed with the partner.
const (
	msgSecWelcomeMember   = "สวัสดีค่ะ เลขา AI พร้อมช่วยแล้วค่ะ พิมพ์คำถามที่ทีมมักถามได้เลย หรือพิมพ์ เมนู เพื่อดูสิ่งที่ใช้ได้ทั้งหมด"
	msgSecWelcomeOwner    = "ยินดีต้อนรับค่ะ คุณเป็นผู้ดูแลของทีมนี้ เริ่มใช้งานได้ใน 3 ขั้น\n1) พิมพ์ \"เข้าเว็บ\" เพื่อเปิดหน้าตั้งค่าเลขา (ใส่ Q&A แคมเปญ เอกสาร)\n2) พิมพ์ \"เชิญสมาชิก\" เพื่อสร้างรหัสให้คนในทีม\n3) ลองถามคำถามในแชตนี้ได้เลย หรือพิมพ์ \"เมนู\""
	msgSecMenuOwner       = "\n\nสำหรับผู้ดูแล\n• เข้าเว็บ : เปิดหน้าตั้งค่าเลขา\n• เชิญสมาชิก : สร้างรหัสเชิญ"
	msgSecEnded           = "บริการเลขา AI ของทีมนี้สิ้นสุดแล้วค่ะ หากต้องการใช้งานต่อ สมัครใหม่ได้ที่ LINE ร้านของเรา"
	msgSecOwnerClaimed    = "คุณเป็นเจ้าของทีมนี้แล้วค่ะ พิมพ์ \"เข้าเว็บ\" เพื่อเปิดหน้าตั้งค่า หรือ \"เชิญสมาชิก\" เพื่อสร้างรหัสให้ทีม"
	msgSecNotMember       = "คุณยังไม่ได้เป็นสมาชิกของทีมนี้ค่ะ ถ้าได้รับรหัสเชิญ (8 ตัวอักษร) จากผู้ดูแล ส่งรหัสนั้นมาในแชตนี้ได้เลย"
	msgSecBadCode         = "รหัสเชิญไม่ถูกต้อง หมดอายุ หรือถูกใช้ไปแล้วค่ะ ขอรหัสใหม่จากผู้ดูแลนะคะ"
	msgSecAlreadyMember   = "คุณเป็นสมาชิกของทีมนี้อยู่แล้วค่ะ พิมพ์คำถามได้เลย"
	msgSecBlocked         = "บัญชีนี้ยังใช้งานไม่ได้ค่ะ กรุณาติดต่อผู้ดูแลของทีม"
	msgSecJoined          = "ยินดีต้อนรับเข้าทีมค่ะ ตอนนี้ใช้เลขา AI ได้แล้ว พิมพ์ \"เมนู\" เพื่อดูว่าถามหรือขออะไรได้บ้าง หรือพิมพ์คำถามได้เลยค่ะ"
	msgSecQAHelp          = "พิมพ์คำถามที่ต้องการได้เลยค่ะ เช่น ลางานต้องแจ้งล่วงหน้ากี่วัน"
	msgSecOwnerOnly       = "เมนูนี้สำหรับผู้ดูแลของทีมเท่านั้นค่ะ"
	msgSecNoAnswer        = "ขออภัยค่ะ ยังไม่มีคำตอบสำหรับเรื่องนี้ ส่งเรื่องให้ผู้ดูแลช่วยเพิ่มแล้วนะคะ\nลองถามเรื่องข้อมูลของทีม แคมเปญ การอบรม เอกสาร ใบสมัคร หรือนัดหมาย หรือกดปุ่มด้านล่างได้เลยค่ะ"
	msgSecTooManyCodes    = "มีรหัสเชิญที่ยังไม่ถูกใช้ครบ %d รหัสแล้วค่ะ รอให้ใช้หรือหมดอายุก่อนค่อยสร้างใหม่"
	msgSecMenu            = "เมนูเลขา AI ค่ะ พิมพ์คำเหล่านี้ได้เลย\n• Sales Campaign : ดูแคมเปญที่เปิดอยู่\n• Training : ดูหลักสูตรอบรม\n• Documents : ดูเอกสารของทีม\n• Application : สมัครสอบ/โครงการ และดูสถานะใบสมัคร\n• Appointment : ดูนัดหมายและจองนัด\n• Q&A : ถามคำถามที่ทีมมักถาม\n\nหรือพิมพ์คำถามของคุณได้เลย"
	msgSecError           = "ขออภัยค่ะ ระบบขัดข้องชั่วคราว ลองใหม่อีกครั้งนะคะ"
	msgSecCampaignEmpty   = "ยังไม่มี Sales Campaign ที่เปิดอยู่ค่ะ"
	msgSecTrainingEmpty   = "ยังไม่มีข้อมูล Training ที่เปิดอยู่ค่ะ"
	msgSecApplicationHelp = "เมนูใบสมัครค่ะ เลือกพิมพ์ประเภทที่ต้องการสมัครได้เลย\n• สมัครสอบตัวแทน\n• สมัครเข้าโครงการ FA Prime\n• สมัครเข้าโครงการ FA Standard\n• สมัครเรียน IC license\n• สมัครสอบ IC license\n\nเมื่อส่งแล้ว หัวหน้าทีมจะติดตามและอัปเดตสถานะให้ค่ะ"
)

const msgSecNoFiles = "ตอนนี้เลขารับเฉพาะข้อความค่ะ ยังอ่านรูปหรือไฟล์ไม่ได้ พิมพ์ข้อความหรือกดเมนูด้านล่างได้เลยนะคะ"

// isFileMessage: message types the secretary cannot read yet (stickers and the like stay silent).
func isFileMessage(t string) bool {
	switch t {
	case "image", "file", "video", "audio":
		return true
	}
	return false
}

type secRole int

const (
	roleNone secRole = iota
	roleMember
	roleOwner
	roleBlocked // a member row exists but is not active
)

type secUser struct {
	role     secRole
	memberID *string // nil for the owner (not a members row)
	teamID   *string
	admin    bool // a member the owner made a co-admin (can use the web page)
}

// canManage: the owner and co-admins may ask for the web login link and invite codes.
func (u secUser) canManage() bool { return u.role == roleOwner || u.admin }

func (s *Server) handleSecretary(clientID, token string, events []lineEvent) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	for _, ev := range events {
		if ev.ReplyToken == "" || ev.Source.UserID == "" {
			continue
		}
		var replies []linebot.Message
		switch {
		case ev.Type == "follow":
			replies = s.withButtons(ctx, clientID, ev.Source.UserID, s.secretaryWelcome(ctx, clientID, ev.Source.UserID))
		case ev.Type == "message" && ev.Message.Type == "text":
			replies = s.secretaryMessages(ctx, clientID, ev.Source.UserID, strings.TrimSpace(ev.Message.Text))
		case ev.Type == "message" && isFileMessage(ev.Message.Type):
			replies = textMessages(msgSecNoFiles)
		default:
			continue
		}
		if err := linebot.Reply(ctx, token, ev.ReplyToken, replies...); err != nil {
			log.Printf("secretary reply: %v", err)
		}
	}
}

func (s *Server) secretaryWelcome(ctx context.Context, clientID, userID string) []string {
	u, err := s.secretaryUser(ctx, clientID, userID)
	if err != nil {
		log.Printf("secretary welcome: %v", err)
		return []string{msgSecError}
	}
	if u.canManage() {
		return []string{msgSecWelcomeOwner}
	}
	if u.role == roleMember {
		return []string{msgSecWelcomeMember}
	}
	return []string{msgSecNotMember}
}

func (s *Server) secretaryUser(ctx context.Context, clientID, userID string) (secUser, error) {
	var isOwner bool
	if err := s.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM clients WHERE id = $1 AND owner_line_user_id = $2)`,
		clientID, userID).Scan(&isOwner); err != nil {
		return secUser{}, err
	}
	if isOwner {
		return secUser{role: roleOwner}, nil
	}
	var id, status string
	var team *string
	var admin bool
	err := s.db.QueryRow(ctx,
		`SELECT id::text, status, team_id::text, is_admin FROM members WHERE client_id = $1 AND line_user_id = $2`,
		clientID, userID).Scan(&id, &status, &team, &admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return secUser{role: roleNone}, nil
	}
	if err != nil {
		return secUser{}, err
	}
	if status != "active" {
		return secUser{role: roleBlocked}, nil
	}
	return secUser{role: roleMember, memberID: &id, teamID: team, admin: admin}, nil
}

func (s *Server) secretaryReply(ctx context.Context, clientID, userID, text string) []string {
	if text == "" {
		return []string{msgSecQAHelp}
	}
	var ended bool
	if err := s.db.QueryRow(ctx, `SELECT status = 'cancelled' FROM clients WHERE id = $1`, clientID).Scan(&ended); err == nil && ended {
		return []string{msgSecEnded}
	}
	u, err := s.secretaryUser(ctx, clientID, userID)
	if err != nil {
		log.Printf("secretary user: %v", err)
		return []string{msgSecError}
	}

	// A code from staff makes the sender the owner (first owner, or a hand-over to a new person).
	if code := strings.ToUpper(strings.TrimSpace(text)); inviteRe.MatchString(code) && (u.role == roleNone || u.role == roleMember) {
		if reply := s.claimOwner(ctx, clientID, userID, code); reply != nil {
			return reply
		}
	}

	switch u.role {
	case roleBlocked:
		return []string{msgSecBlocked}
	case roleNone:
		if code := strings.ToUpper(text); inviteRe.MatchString(code) {
			return s.claimInvite(ctx, clientID, userID, code)
		}
		return []string{msgSecNotMember}
	}

	// Menu words and commands must still be the whole message, but spaces, punctuation (a stray
	// quote copied from a chat) and polite endings (ค่ะ, นะ) are ignored. Nothing is guessed here:
	// the login link and invite code are only created for exactly these words.
	cmd := qamatch.Normalize(text)
	switch {
	case cmd == "เมนู" || cmd == "menu" || cmd == "help" || cmd == "ช่วยเหลือ":
		if u.canManage() {
			return []string{msgSecMenu + msgSecMenuOwner}
		}
		return []string{msgSecMenu}
	case cmd == "qa":
		return []string{msgSecQAHelp}
	case cmd == "documents":
		return s.documentsReply(ctx, clientID)
	case cmd == "salescampaign":
		return s.campaignsReply(ctx, clientID)
	case cmd == "training":
		return s.trainingReply(ctx, clientID)
	case cmd == "application":
		return s.applicationsReply(ctx, clientID, userID)
	case cmd == "appointment":
		return s.appointmentsReply(ctx, clientID, userID)
	case isLoginWord(cmd):
		if !u.canManage() {
			return []string{msgSecOwnerOnly}
		}
		return s.createLoginLink(ctx, clientID, userID)
	case isInviteWord(cmd):
		if !u.canManage() {
			return []string{msgSecOwnerOnly}
		}
		return s.createInvite(ctx, clientID)
	}
	if appointmentReply := s.appointmentAction(ctx, clientID, userID, text); appointmentReply != nil {
		return appointmentReply
	}
	if appType := applicationTypeFromText(text); appType != "" {
		return s.submitApplication(ctx, clientID, userID, u, appType)
	}
	return s.answerQuestion(ctx, clientID, userID, u, text)
}

func (s *Server) answerQuestion(ctx context.Context, clientID, userID string, u secUser, text string) []string {
	rows, err := s.db.Query(ctx,
		`SELECT id::text, question, answer, keywords
		   FROM qa_items
		  WHERE client_id = $1 AND status = 'active'
		    AND (team_ids IS NULL OR $3 OR $2::uuid = ANY(team_ids))`,
		clientID, u.teamID, u.role == roleOwner)
	if err != nil {
		log.Printf("secretary qa: %v", err)
		return []string{msgSecError}
	}
	defer rows.Close()

	var items []qamatch.Item
	for rows.Next() {
		var it qamatch.Item
		if err := rows.Scan(&it.ID, &it.Question, &it.Answer, &it.Keywords); err != nil {
			log.Printf("secretary qa scan: %v", err)
			return []string{msgSecError}
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		log.Printf("secretary qa rows: %v", err)
		return []string{msgSecError}
	}

	res := qamatch.Match(text, items)
	switch res.Kind {
	case qamatch.Exact, qamatch.Keyword, qamatch.Similar:
		return []string{clip(res.Best.Answer)}
	case qamatch.Ambiguous:
		var b strings.Builder
		b.WriteString("ไม่แน่ใจว่าคุณหมายถึงข้อไหนค่ะ\n")
		for i, c := range res.Candidates {
			fmt.Fprintf(&b, "%d) %s\n", i+1, c.Question)
		}
		b.WriteString("พิมพ์คำถามที่ต้องการอีกครั้งได้เลยค่ะ")
		return []string{b.String()}
	}

	// No Q&A matched. Understand ordinary wording (menus, greetings; optional AI pick) before giving up.
	if reply := s.routeFreeText(ctx, clientID, userID, text, items); reply != nil {
		return reply
	}
	s.logUnanswered(ctx, clientID, u.memberID, text)
	return []string{msgSecNoAnswer}
}

// logUnanswered keeps a question the bot could not answer so the admin can turn it into
// a Q&A. The same open text is stored once. The text is not written to the server log.
func (s *Server) logUnanswered(ctx context.Context, clientID string, memberID *string, text string) {
	r := []rune(text)
	if len(r) > maxQuestionRunes {
		text = string(r[:maxQuestionRunes])
	}
	_, err := s.db.Exec(ctx,
		`INSERT INTO qa_unanswered (client_id, member_id, text)
		 SELECT $1::uuid, $2::uuid, $3::text
		  WHERE NOT EXISTS (
		    SELECT 1 FROM qa_unanswered WHERE client_id = $1::uuid AND NOT resolved AND text = $3::text)`,
		clientID, memberID, text)
	if err != nil {
		log.Printf("log unanswered: %v", err)
	}
}

// createInvite makes a single-use code (valid 7 days) for this client only.
// TODO(partner): does the owner count toward the package's max_members, and is approval needed?
func (s *Server) createInvite(ctx context.Context, clientID string) []string {
	var open int
	if err := s.db.QueryRow(ctx,
		`SELECT count(*) FROM invites WHERE client_id = $1 AND used_by IS NULL AND expires_at > now()`,
		clientID).Scan(&open); err != nil {
		log.Printf("invite count: %v", err)
		return []string{msgSecError}
	}
	if open >= maxOpenInvites {
		return []string{fmt.Sprintf(msgSecTooManyCodes, maxOpenInvites)}
	}

	for attempt := 0; attempt < 3; attempt++ {
		code, err := newInviteCode()
		if err != nil {
			log.Printf("invite code: %v", err)
			return []string{msgSecError}
		}
		tag, err := s.db.Exec(ctx,
			`INSERT INTO invites (client_id, code, expires_at) VALUES ($1, $2, $3) ON CONFLICT (code) DO NOTHING`,
			clientID, code, time.Now().Add(inviteTTL))
		if err != nil {
			log.Printf("invite insert: %v", err)
			return []string{msgSecError}
		}
		if tag.RowsAffected() == 1 {
			text := fmt.Sprintf(
				"รหัสเชิญ: %s\nใช้ได้ 1 คน หมดอายุใน 7 วัน\nให้ลูกทีมเพิ่มเพื่อน LINE OA นี้ แล้วส่งรหัสนี้มาในแชตได้เลยค่ะ", code)
			// One tap for the invited person: opens this OA's chat with the code already typed.
			var basicID string
			if err := s.db.QueryRow(ctx,
				`SELECT COALESCE(basic_id, '') FROM line_channels WHERE client_id = $1 AND kind = 'client' LIMIT 1`,
				clientID).Scan(&basicID); err == nil && basicID != "" {
				text += fmt.Sprintf("\n\nหรือส่งลิงก์นี้ให้ลูกทีม กดครั้งเดียวก็เข้าแชตพร้อมรหัสแล้ว:\nhttps://line.me/R/oaMessage/%s/?%s", basicID, code)
			}
			return []string{text}
		}
	}
	return []string{msgSecError}
}

func newInviteCode() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, 8)
	for i, b := range buf {
		// 256 is a multiple of the 32-character alphabet, so the modulo adds no bias.
		out[i] = inviteAlphabet[int(b)%len(inviteAlphabet)]
	}
	return string(out), nil
}

// claimInvite turns a valid code into an active membership of THIS client. The code is
// looked up with client_id from the channel, so a code from another client never works here.
func (s *Server) claimInvite(ctx context.Context, clientID, userID, code string) []string {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		log.Printf("claim begin: %v", err)
		return []string{msgSecError}
	}
	defer tx.Rollback(ctx)

	var inviteID string
	var team *string
	err = tx.QueryRow(ctx,
		`SELECT id::text, team_id::text FROM invites
		  WHERE client_id = $1 AND code = $2 AND used_by IS NULL AND expires_at > now()
		  FOR UPDATE`, clientID, code).Scan(&inviteID, &team)
	if errors.Is(err, pgx.ErrNoRows) {
		return []string{msgSecBadCode}
	}
	if err != nil {
		log.Printf("claim lookup: %v", err)
		return []string{msgSecError}
	}

	// A disabled member must not be able to re-enable themselves with a fresh code.
	var memberID string
	err = tx.QueryRow(ctx,
		`INSERT INTO members (client_id, team_id, line_user_id, status)
		 VALUES ($1, $2::uuid, $3, 'active')
		 ON CONFLICT (client_id, line_user_id) DO NOTHING
		 RETURNING id::text`, clientID, team, userID).Scan(&memberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return []string{msgSecAlreadyMember}
	}
	if err != nil {
		log.Printf("claim member: %v", err)
		return []string{msgSecError}
	}
	if _, err := tx.Exec(ctx, `UPDATE invites SET used_by = $1 WHERE id = $2`, memberID, inviteID); err != nil {
		log.Printf("claim mark: %v", err)
		return []string{msgSecError}
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("claim commit: %v", err)
		return []string{msgSecError}
	}
	return []string{msgSecJoined}
}

func clip(s string) string {
	r := []rune(s)
	if len(r) <= maxReplyRunes {
		return s
	}
	return string(r[:maxReplyRunes]) + "…"
}

// Whole-message words (after qamatch.Normalize) that mean "send me the web login link" / "make an
// invite code". Only the owner gets either, so wider wording is safe: a member typing them just
// hears that the command is for the team admin.
func isLoginWord(cmd string) bool {
	switch cmd {
	case "เข้าเว็บ", "เข้าเว็บไซต์", "เปิดเว็บ", "ขอลิงก์เข้าเว็บ", "ลิงก์เข้าเว็บ", "ลิงค์เข้าเว็บ", "เว็บ", "เว็บไซต์", "เข้าสู่ระบบ", "ตั้งค่า", "จัดการ", "login", "admin", "แอดมิน", "หน้าเว็บ":
		return true
	}
	return false
}

func isInviteWord(cmd string) bool {
	switch cmd {
	case "เชิญสมาชิก", "เชิญ", "เพิ่มสมาชิก", "สร้างรหัสเชิญ", "รหัสเชิญ", "ขอรหัสเชิญ", "เชิญคนเข้าทีม":
		return true
	}
	return false
}

// claimOwner: nil means "not an owner code", so the text goes on to the normal invite-code flow.
func (s *Server) claimOwner(ctx context.Context, clientID, userID, code string) []string {
	tag, err := s.db.Exec(ctx,
		`UPDATE clients SET owner_line_user_id = $2, owner_changed_at = now(), owner_claim_code = NULL, owner_claim_expires = NULL
		  WHERE id = $1 AND owner_claim_code = $3 AND owner_claim_expires > now() AND status <> 'cancelled'`,
		clientID, userID, code)
	if err != nil {
		log.Printf("claim owner: %v", err)
		return nil
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	log.Printf("owner set for client %s", clientID)
	return []string{msgSecOwnerClaimed}
}
