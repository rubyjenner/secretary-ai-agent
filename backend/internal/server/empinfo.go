package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"secretary-ai-agent/backend/internal/linebot"
	"secretary-ai-agent/backend/internal/secrets"
)

// ข้อมูลพนักงาน แวนเนส พลัส — a separate LINE OA (line_channels.kind = 'empinfo').
// The employee records are kept in a Google Sheet (gsheet.go, empsheet.go); an approved person asks the
// bot for a name and gets that employee's card. Read only: nothing is ever written back to the sheet.
//
// Wording of the bot replies is a draft: to be reviewed with the partner.

const (
	msgEmpError        = "ขออภัยค่ะ ระบบขัดข้องชั่วคราว ลองใหม่อีกครั้งนะคะ"
	msgEmpPending      = "สวัสดีค่ะ บัญชี LINE นี้ต้องให้แอดมินอนุมัติสิทธิ์ก่อนจึงจะดูข้อมูลพนักงานได้ ส่งคำขอให้แล้วค่ะ รอแอดมินอนุมัติสักครู่ แล้วพิมพ์ชื่อพนักงานมาใหม่ได้เลยนะคะ"
	msgEmpBlocked      = "บัญชี LINE นี้ยังไม่มีสิทธิ์ดูข้อมูลพนักงานค่ะ หากต้องการใช้งาน ติดต่อแอดมินได้เลยนะคะ"
	msgEmpSearchPrompt = "พิมพ์ชื่อ นามสกุล ชื่อเล่น หรือเลขพนักงานได้เลยค่ะ พิมพ์แค่ต้นชื่อก็ได้ เช่น \"สม\" หรือพิมพ์เป็นประโยค เช่น \"ขอข้อมูลคุณสมชาย\""
	msgEmpHelp         = "พิมพ์ชื่อ นามสกุล ชื่อเล่น หรือเลขพนักงาน เพื่อดูการ์ดข้อมูลพนักงานได้เลยค่ะ เช่น \"ขอข้อมูล สมชาย\" หรือ \"V001\""
)

// ---------------- LINE bot ----------------

func (s *Server) handleEmpInfo(token string, events []lineEvent) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	for _, ev := range events {
		if ev.ReplyToken == "" || ev.Source.UserID == "" {
			continue
		}
		var replies []linebot.Message
		switch {
		case ev.Type == "follow":
			replies = s.empReplies(ctx, token, ev.Source.UserID, "")
		case ev.Type == "message" && ev.Message.Type == "text":
			replies = s.empReplies(ctx, token, ev.Source.UserID, strings.TrimSpace(ev.Message.Text))
		default:
			continue
		}
		if err := linebot.Reply(ctx, token, ev.ReplyToken, replies...); err != nil {
			log.Printf("empinfo reply: %v", err)
		}
	}
}

type empViewer struct {
	status string // pending | approved | blocked
	name   string
	isNew  bool
}

// empViewerOf finds (or registers as pending) the person who wrote to the OA.
func (s *Server) empViewerOf(ctx context.Context, token, userID string) (empViewer, error) {
	var v empViewer
	err := s.db.QueryRow(ctx, `SELECT status, display_name FROM employee_viewers WHERE line_user_id = $1`, userID).Scan(&v.status, &v.name)
	if err == nil {
		return v, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return v, err
	}
	name, _ := linebot.DisplayName(ctx, token, userID) // the name only helps the admin; ignore failures
	tag, err := s.db.Exec(ctx,
		`INSERT INTO employee_viewers (line_user_id, display_name) VALUES ($1, $2) ON CONFLICT (line_user_id) DO NOTHING`, userID, name)
	if err != nil {
		return v, err
	}
	return empViewer{status: "pending", name: name, isNew: tag.RowsAffected() == 1}, nil
}

func (s *Server) empReplies(ctx context.Context, token, userID, text string) []linebot.Message {
	v, err := s.empViewerOf(ctx, token, userID)
	if err != nil {
		log.Printf("empinfo viewer: %v", err)
		return textMessages(msgEmpError)
	}
	switch v.status {
	case "blocked":
		return textMessages(msgEmpBlocked)
	case "approved":
		// handled below
	default:
		if v.isNew {
			who := v.name
			if who == "" {
				who = "(ไม่ทราบชื่อ)"
			}
			go s.notifyTeam("มีคนขอสิทธิ์ดูข้อมูลพนักงาน (OA ข้อมูลพนักงาน แวนเนส พลัส): " + who + "\nอนุมัติได้ที่เว็บ เมนู ข้อมูลพนักงาน > ผู้มีสิทธิ์ดู")
		}
		return textMessages(msgEmpPending)
	}

	if text == "" {
		return textMessages("สวัสดีค่ะ ข้อมูลพนักงาน แวนเนส พลัส ยินดีให้บริการค่ะ\n" + msgEmpHelp)
	}
	if month, matched, ok := parseEmpSummaryCommand(text, todayBangkok()); matched {
		if !ok {
			return textMessages(msgEmpSummaryBad)
		}
		return s.empMonthlySummaryForMonth(ctx, v, month)
	}
	if _, _, ok := parseEmpList(text); ok {
		return textMessages("เพื่อให้ดูเฉพาะข้อมูลที่ต้องการ กรุณาพิมพ์ชื่อ นามสกุล ชื่อเล่น หรือเลขพนักงานที่ต้องการค้นหาได้เลยค่ะ")
	}
	switch empIntent(text) {
	case "menu", "greet":
		return textMessages(msgEmpHelp)
	case "searchprompt":
		return textMessages(msgEmpSearchPrompt)
	}
	return s.empSearch(ctx, v, text)
}

func (s *Server) empSearch(ctx context.Context, v empViewer, text string) []linebot.Message {
	words := empSearchWords(text)
	if len(words) == 0 {
		return textMessages(msgEmpHelp)
	}
	if !s.emp.configured() {
		return textMessages("ยังไม่ได้เชื่อมต่อข้อมูลพนักงานค่ะ แจ้งแอดมินให้ตั้งค่า Google Sheet ก่อนนะคะ")
	}
	data, err := s.emp.get(ctx)
	if err != nil {
		log.Printf("empinfo sheet: %v", err)
		return textMessages(msgEmpError)
	}
	m := matchEmployees(data.Emps, text)
	found := m.People
	if !m.Exact && len(found) > 0 {
		// a near match only (typo): never open personal data on a guess, ask first
		head := "ไม่พบชื่อที่ตรงเป๊ะค่ะ หมายถึงคนใดคนหนึ่งนี้ไหมคะ? กดเลือกเพื่อดูการ์ด:"
		if m.Prefix {
			head = fmt.Sprintf("พบ %d คนที่ขึ้นต้นด้วย \"%s\" ค่ะ กดเลือกคนที่ต้องการได้เลย:", m.Total, m.Typed)
			if m.More {
				head = fmt.Sprintf("พบ %d คนที่ขึ้นต้นด้วย \"%s\" ค่ะ แสดง %d คนแรก ลองพิมพ์ให้ยาวขึ้นอีกนิดเพื่อให้เจาะจง หรือกดเลือกจากนี้:", m.Total, m.Typed, len(found))
			}
		}
		return []linebot.Message{linebot.TextQuick(head+"\n"+empLines(found), empQuick(found)...)}
	}

	switch {
	case len(found) == 0:
		return textMessages(fmt.Sprintf("ไม่พบพนักงาน \"%s\" ค่ะ ลองพิมพ์ชื่อ นามสกุล ชื่อเล่น หรือเลขพนักงานอีกครั้งนะคะ", words[0]))
	case len(found) == 1:
		e := found[0]
		who := v.name
		if who == "" {
			who = "LINE"
		}
		s.auditSystem(ctx, "emp_viewed", e.EmpNo+" ← "+who)
		return []linebot.Message{empCard(e, data.Fields, todayBangkok())}
	}

	head := fmt.Sprintf("พบ %d คนที่ตรงกับ \"%s\" ค่ะ กดเลือกคนที่ต้องการได้เลย:", len(found), words[0])
	if m.More {
		head = fmt.Sprintf("พบหลายคนที่ตรงกับ \"%s\" ค่ะ ลองพิมพ์ชื่อและนามสกุลให้เจาะจงขึ้น หรือเลือกจากรายการนี้:", words[0])
	}
	return []linebot.Message{linebot.TextQuick(head+"\n"+empLines(found), empQuick(found)...)}
}

// empList shows one page of the full list (the "รายชื่อ" button), with buttons to turn pages.
func (s *Server) empList(ctx context.Context, v empViewer, page int, includeEnded bool) []linebot.Message {
	if !s.emp.configured() {
		return textMessages("ยังไม่ได้เชื่อมต่อข้อมูลพนักงานค่ะ แจ้งแอดมินให้ตั้งค่า Google Sheet ก่อนนะคะ")
	}
	data, err := s.emp.get(ctx)
	if err != nil {
		log.Printf("empinfo sheet: %v", err)
		return textMessages(msgEmpError)
	}
	lp := buildEmpList(data.Emps, page, includeEnded, todayBangkok())
	who := v.name
	if who == "" {
		who = "LINE"
	}
	s.auditSystem(ctx, "emp_list", fmt.Sprintf("หน้า %d ← %s", lp.Page, who))
	var items []linebot.QuickReply
	if lp.Page > 1 {
		items = append(items, linebot.QuickReply{Label: "◀ หน้าก่อนหน้า", Text: listCmd(lp.Page-1, includeEnded)})
	}
	if lp.Page < lp.Pages {
		items = append(items, linebot.QuickReply{Label: "หน้าถัดไป ▶", Text: listCmd(lp.Page+1, includeEnded)})
	}
	if includeEnded {
		items = append(items, linebot.QuickReply{Label: "เฉพาะที่ทำงานอยู่", Text: listCmd(1, false)})
	} else {
		items = append(items, linebot.QuickReply{Label: "รวมคนที่ลาออก", Text: listCmd(1, true)})
	}
	return []linebot.Message{linebot.TextQuick(lp.Text, items...)}
}

func empLines(list []employee) string {
	var lines []string
	for _, e := range list {
		line := e.EmpNo + "  " + e.title()
		if e.Nickname != "" {
			line += " (" + e.Nickname + ")"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// empQuick makes one button per person; tapping sends the employee number, which matches exactly.
func empQuick(list []employee) []linebot.QuickReply {
	var items []linebot.QuickReply
	for _, e := range list {
		label := e.title()
		if e.Nickname != "" {
			label = e.Nickname + " " + e.title()
		}
		items = append(items, linebot.QuickReply{Label: label, Text: e.EmpNo})
	}
	return items
}

func (s *Server) auditSystem(ctx context.Context, action, target string) {
	if _, err := s.db.Exec(ctx, `INSERT INTO audit_log (actor, action, target) VALUES ('system', $1, $2)`, action, target); err != nil {
		log.Printf("audit log: %v", err)
	}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// ---------------- who may use the bot ----------------

func (s *Server) listEmpViewers(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT id::text, display_name, status, created_at, decided_at FROM employee_viewers
		  ORDER BY (status = 'pending') DESC, created_at DESC LIMIT 500`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct {
		ID        string     `json:"id"`
		Name      string     `json:"display_name"`
		Status    string     `json:"status"`
		CreatedAt time.Time  `json:"created_at"`
		DecidedAt *time.Time `json:"decided_at"`
	}
	out := []row{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.ID, &r.Name, &r.Status, &r.CreatedAt, &r.DecidedAt); err != nil {
			return err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) setEmpViewerStatus(status string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id := c.Params("id")
		if _, err := uuid.Parse(id); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid id")
		}
		var name string
		err := s.db.QueryRow(c.Context(),
			`UPDATE employee_viewers SET status = $2, decided_at = now() WHERE id = $1 RETURNING display_name`, id, status).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบรายการ")
		}
		if err != nil {
			return err
		}
		s.auditPlatform(c.Context(), "emp_viewer_"+status, name)
		return c.SendStatus(fiber.StatusNoContent)
	}
}

// deleteEmpViewer forgets a person; if they write to the OA again they appear as a new request.
func (s *Server) deleteEmpViewer(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var name string
	err := s.db.QueryRow(c.Context(), `DELETE FROM employee_viewers WHERE id = $1 RETURNING display_name`, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "ไม่พบรายการ")
	}
	if err != nil {
		return err
	}
	s.auditPlatform(c.Context(), "emp_viewer_removed", name)
	return c.SendStatus(fiber.StatusNoContent)
}

// ---------------- the OA itself ----------------

func (s *Server) getEmpChannel(c *fiber.Ctx) error {
	var channelID, basicID string
	err := s.db.QueryRow(c.Context(),
		`SELECT channel_id, COALESCE(basic_id, '') FROM line_channels WHERE kind = 'empinfo' AND active LIMIT 1`).Scan(&channelID, &basicID)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(fiber.Map{"connected": false})
	}
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"connected": true, "channel_id": channelID, "basic_id": basicID, "webhook_path": "/webhook/" + channelID})
}

func (s *Server) putEmpChannel(c *fiber.Ctx) error {
	var in struct {
		ChannelID     string `json:"channel_id"`
		ChannelSecret string `json:"channel_secret"`
		AccessToken   string `json:"access_token"`
		BasicID       string `json:"basic_id"`
	}
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลไม่ถูกต้อง")
	}
	in.ChannelID = strings.TrimSpace(in.ChannelID)
	in.ChannelSecret = strings.TrimSpace(in.ChannelSecret)
	in.AccessToken = strings.TrimSpace(in.AccessToken)
	in.BasicID = strings.TrimSpace(in.BasicID)
	if in.ChannelID == "" || in.ChannelSecret == "" || in.AccessToken == "" {
		return fiber.NewError(fiber.StatusBadRequest, "กรอก Channel ID, Channel secret และ Access token ให้ครบ")
	}
	if in.BasicID != "" && !strings.HasPrefix(in.BasicID, "@") {
		in.BasicID = "@" + in.BasicID
	}
	secretEnc, err := secrets.Encrypt(in.ChannelSecret)
	if err != nil {
		return err
	}
	tokenEnc, err := secrets.Encrypt(in.AccessToken)
	if err != nil {
		return err
	}
	ctx := c.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM line_channels WHERE kind = 'empinfo'`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO line_channels (kind, channel_id, channel_secret_enc, access_token_enc, basic_id)
		 VALUES ('empinfo', $1, $2, $3, NULLIF($4, ''))`,
		in.ChannelID, secretEnc, tokenEnc, in.BasicID); err != nil {
		if isUniqueViolation(err) {
			return fiber.NewError(fiber.StatusConflict, "Channel ID นี้ถูกใช้กับ OA อื่นแล้ว")
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.auditPlatform(ctx, "empinfo_oa_attached", in.ChannelID)
	return c.JSON(fiber.Map{"connected": true, "channel_id": in.ChannelID, "basic_id": in.BasicID, "webhook_path": "/webhook/" + in.ChannelID})
}

// sheetStatus reads the sheet right now and tells the admin what it found (or why it failed).
func (s *Server) sheetStatus(c *fiber.Ctx) error {
	out := fiber.Map{"configured": s.emp.configured(), "ok": false}
	if !s.emp.configured() {
		out["error"] = s.empInitErr
		if out["error"] == "" {
			out["error"] = "ยังไม่ได้ตั้งค่า GOOGLE_SHEET_ID และ GOOGLE_SERVICE_ACCOUNT_JSON ในไฟล์ .env"
		}
		return c.JSON(out)
	}
	out["service_account"] = s.emp.client.email
	d, err := s.emp.refresh(c.Context())
	if err != nil {
		out["error"] = err.Error()
		return c.JSON(out)
	}
	labels := make([]string, 0, len(d.Fields))
	for _, f := range d.Fields {
		labels = append(labels, f.Label)
	}
	out["ok"] = true
	out["employees"] = len(d.Emps)
	out["extra_columns"] = labels
	out["warnings"] = d.Warn
	return c.JSON(out)
}
