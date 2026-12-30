package server

import (
	"context"
	"log"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// Linking a LINE group to team alerts. A person on the team makes a code in the web (settings page),
// then types "เชื่อมกลุ่ม CODE" in a group that has the storefront OA. The code is single-use and
// lasts 30 minutes, so a stranger who adds the public OA to their own group cannot receive alerts.

const notifyGroupWord = "เชื่อมกลุ่ม"

// handleNotifyGroup returns the reply for a message in a group, or "" to stay silent.
func (s *Server) handleNotifyGroup(ctx context.Context, ev lineEvent) string {
	if ev.Type != "message" || ev.Message.Type != "text" {
		return ""
	}
	fields := strings.Fields(strings.TrimSpace(ev.Message.Text))
	if len(fields) != 2 || fields[0] != notifyGroupWord {
		return ""
	}
	groupID := ev.Source.GroupID
	if groupID == "" {
		groupID = ev.Source.RoomID
	}
	code := strings.ToUpper(fields[1])
	if groupID == "" || !inviteRe.MatchString(code) {
		return "รหัสไม่ถูกต้องค่ะ ขอรหัสใหม่ที่หน้า ตั้งค่า ของเว็บทีมงาน"
	}
	tag, err := s.db.Exec(ctx, `DELETE FROM team_notify_codes WHERE code = $1 AND expires_at > now()`, code)
	if err != nil {
		log.Printf("notify group code: %v", err)
		return "ขออภัยค่ะ ระบบขัดข้อง ลองใหม่อีกครั้ง"
	}
	if tag.RowsAffected() == 0 {
		return "รหัสไม่ถูกต้องหรือหมดอายุแล้วค่ะ ขอรหัสใหม่ที่หน้า ตั้งค่า ของเว็บทีมงาน"
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO team_notify_groups (group_id) VALUES ($1) ON CONFLICT DO NOTHING`, groupID); err != nil {
		log.Printf("notify group insert: %v", err)
		return "ขออภัยค่ะ ระบบขัดข้อง ลองใหม่อีกครั้ง"
	}
	s.auditPlatform(ctx, "notify_group.link", "line group")
	return "เชื่อมกลุ่มนี้แล้วค่ะ จากนี้ถ้ามีคำขอใช้บริการ สลิป หรือข้อความถึงทีมงานใหม่ จะแจ้งในกลุ่มนี้"
}

// createNotifyCode: POST /api/platform/notify-code
func (s *Server) createNotifyCode(c *fiber.Ctx) error {
	code, err := newInviteCode()
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(c.Context(), `DELETE FROM team_notify_codes WHERE expires_at < now()`); err != nil {
		return err
	}
	if _, err := s.db.Exec(c.Context(),
		`INSERT INTO team_notify_codes (code, expires_at) VALUES ($1, now() + interval '30 minutes')`, code); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": code, "minutes": 30})
}

// notifyGroupCount: GET /api/platform/notify-groups
func (s *Server) notifyGroupCount(c *fiber.Ctx) error {
	var n int
	if err := s.db.QueryRow(c.Context(), `SELECT count(*) FROM team_notify_groups`).Scan(&n); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"count": n})
}

// clearNotifyGroups: DELETE /api/platform/notify-groups — unlink every group.
func (s *Server) clearNotifyGroups(c *fiber.Ctx) error {
	if _, err := s.db.Exec(c.Context(), `DELETE FROM team_notify_groups`); err != nil {
		return err
	}
	s.auditPlatform(c.Context(), "notify_group.clear", "all")
	return c.JSON(fiber.Map{"ok": true})
}
