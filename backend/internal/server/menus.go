package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// Times are stored in UTC; messages show Thai time (UTC+7). A fixed offset is used because the
// container image has no time zone database.
var thaiTZ = time.FixedZone("ICT", 7*60*60)

const maxMenuText = 2000

type menuContent struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	URL         string     `json:"url"`
	StartsAt    *time.Time `json:"starts_at"`
	EndsAt      *time.Time `json:"ends_at"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type menuContentInput struct {
	Title       string     `json:"title"`
	Description string     `json:"description"`
	URL         string     `json:"url"`
	StartsAt    *time.Time `json:"starts_at"`
	EndsAt      *time.Time `json:"ends_at"`
	Status      string     `json:"status"`
}

func (in *menuContentInput) clean() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.URL = strings.TrimSpace(in.URL)
	in.Status = strings.TrimSpace(in.Status)

	if in.Title == "" || len([]rune(in.Title)) > 200 {
		return errors.New("กรุณากรอกชื่อ ไม่เกิน 200 ตัวอักษร")
	}
	if len([]rune(in.Description)) > maxMenuText {
		return errors.New("รายละเอียดต้องไม่เกิน 2,000 ตัวอักษร")
	}
	if len([]rune(in.URL)) > maxDocURLRunes {
		return errors.New("ลิงก์ยาวเกินไป")
	}
	if in.URL != "" {
		if err := checkDocURL(in.URL); err != nil {
			return err
		}
	}
	if in.StartsAt != nil && in.EndsAt != nil && in.EndsAt.Before(*in.StartsAt) {
		return errors.New("วันสิ้นสุดต้องไม่อยู่ก่อนวันเริ่มต้น")
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "paused" {
		return errors.New("สถานะไม่ถูกต้อง")
	}

	return nil
}

func (s *Server) listMenuContent(c *fiber.Ctx, table string) error {
	// table is selected only by the fixed handlers below, never from user input.
	rows, err := s.db.Query(
		c.Context(),
		`SELECT id::text,title,description,url,starts_at,ends_at,status,created_at,updated_at
		 FROM `+table+`
		 WHERE client_id=$1
		 ORDER BY COALESCE(starts_at,created_at) DESC, created_at DESC
		 LIMIT 300`,
		clientID(c),
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	out := []menuContent{}
	for rows.Next() {
		var x menuContent
		if err := rows.Scan(
			&x.ID,
			&x.Title,
			&x.Description,
			&x.URL,
			&x.StartsAt,
			&x.EndsAt,
			&x.Status,
			&x.CreatedAt,
			&x.UpdatedAt,
		); err != nil {
			return err
		}
		out = append(out, x)
	}

	if err := rows.Err(); err != nil {
		return err
	}

	return c.JSON(out)
}

func (s *Server) createMenuContent(c *fiber.Ctx, table string) error {
	var in menuContentInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(400, "invalid body")
	}
	if err := in.clean(); err != nil {
		return fiber.NewError(400, err.Error())
	}

	var id string
	err := s.db.QueryRow(
		c.Context(),
		`INSERT INTO `+table+`
		 (client_id,title,description,url,starts_at,ends_at,status)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)
		 RETURNING id::text`,
		clientID(c),
		in.Title,
		in.Description,
		in.URL,
		in.StartsAt,
		in.EndsAt,
		in.Status,
	).Scan(&id)
	if err != nil {
		return err
	}

	s.auditClient(c.Context(), clientID(c).String(), "menu_created", table+":"+in.Title)
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (s *Server) updateMenuContent(c *fiber.Ctx, table string) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid id")
	}

	var in menuContentInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(400, "invalid body")
	}
	if err := in.clean(); err != nil {
		return fiber.NewError(400, err.Error())
	}

	tag, err := s.db.Exec(
		c.Context(),
		`UPDATE `+table+`
		 SET title=$3,
		     description=$4,
		     url=$5,
		     starts_at=$6,
		     ends_at=$7,
		     status=$8,
		     updated_at=now()
		 WHERE client_id=$1 AND id=$2`,
		clientID(c),
		id,
		in.Title,
		in.Description,
		in.URL,
		in.StartsAt,
		in.EndsAt,
		in.Status,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "not found")
	}

	s.auditClient(c.Context(), clientID(c).String(), "menu_updated", table+":"+in.Title)
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) deleteMenuContent(c *fiber.Ctx, table string) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid id")
	}
	// Remember the title for the history: once deleted it can not be looked up. table is fixed
	// by the handlers above, never from user input.
	title := s.lookupText(c.Context(), `SELECT title FROM `+table+` WHERE client_id=$1 AND id=$2`, clientID(c), id)

	tag, err := s.db.Exec(
		c.Context(),
		`DELETE FROM `+table+` WHERE client_id=$1 AND id=$2`,
		clientID(c),
		id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "not found")
	}

	s.auditClient(c.Context(), clientID(c).String(), "menu_deleted", table+":"+title)
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) listCampaigns(c *fiber.Ctx) error {
	return s.listMenuContent(c, "sales_campaigns")
}

func (s *Server) createCampaign(c *fiber.Ctx) error {
	return s.createMenuContent(c, "sales_campaigns")
}

func (s *Server) updateCampaign(c *fiber.Ctx) error {
	return s.updateMenuContent(c, "sales_campaigns")
}

func (s *Server) deleteCampaign(c *fiber.Ctx) error {
	return s.deleteMenuContent(c, "sales_campaigns")
}

func (s *Server) listTraining(c *fiber.Ctx) error {
	return s.listMenuContent(c, "training_items")
}

func (s *Server) createTraining(c *fiber.Ctx) error {
	return s.createMenuContent(c, "training_items")
}

func (s *Server) updateTraining(c *fiber.Ctx) error {
	return s.updateMenuContent(c, "training_items")
}

func (s *Server) deleteTraining(c *fiber.Ctx) error {
	return s.deleteMenuContent(c, "training_items")
}

// -----------------------------------------------------------------------------
// Applications
// -----------------------------------------------------------------------------

type applicationItem struct {
	ID                  string    `json:"id"`
	ApplicantName       string    `json:"applicant_name"`
	ApplicantLineUserID string    `json:"applicant_line_user_id"`
	ApplicationType     string    `json:"application_type"`
	Status              string    `json:"status"`
	Note                string    `json:"note"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

func (s *Server) listApplications(c *fiber.Ctx) error {
	// COALESCE รองรับข้อมูลเก่าที่ applicant_line_user_id ยังเป็น NULL
	rows, err := s.db.Query(
		c.Context(),
		`SELECT id::text,
		        applicant_name,
		        COALESCE(applicant_line_user_id, ''),
		        application_type,
		        status,
		        note,
		        created_at,
		        updated_at
		 FROM applications
		 WHERE client_id=$1
		 ORDER BY created_at DESC
		 LIMIT 500`,
		clientID(c),
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	out := []applicationItem{}
	for rows.Next() {
		var a applicationItem
		if err := rows.Scan(
			&a.ID,
			&a.ApplicantName,
			&a.ApplicantLineUserID,
			&a.ApplicationType,
			&a.Status,
			&a.Note,
			&a.CreatedAt,
			&a.UpdatedAt,
		); err != nil {
			return err
		}
		out = append(out, a)
	}

	if err := rows.Err(); err != nil {
		return err
	}

	return c.JSON(out)
}

func (s *Server) updateApplication(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid id")
	}

	var in struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}

	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(400, "invalid body")
	}

	in.Status = strings.TrimSpace(in.Status)
	in.Note = strings.TrimSpace(in.Note)

	if in.Status != "received" &&
		in.Status != "reviewing" &&
		in.Status != "approved" &&
		in.Status != "rejected" {
		return fiber.NewError(400, "สถานะไม่ถูกต้อง")
	}

	if len([]rune(in.Note)) > 1000 {
		return fiber.NewError(400, "หมายเหตุต้องไม่เกิน 1,000 ตัวอักษร")
	}
	var applicant, kind, prevStatus string
	_ = s.db.QueryRow(c.Context(),
		`SELECT COALESCE(applicant_line_user_id,''), application_type, status FROM applications WHERE client_id=$1 AND id=$2`,
		clientID(c), id).Scan(&applicant, &kind, &prevStatus)

	tag, err := s.db.Exec(
		c.Context(),
		`UPDATE applications
		 SET status=$3,
		     note=$4,
		     reviewer_line_user_id=(
		         SELECT owner_line_user_id FROM clients WHERE id=$1
		     ),
		     updated_at=now()
		 WHERE client_id=$1 AND id=$2`,
		clientID(c),
		id,
		in.Status,
		in.Note,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "not found")
	}

	s.auditClient(c.Context(), clientID(c).String(), "application_status", kind+":"+in.Status)
	if applicant != "" && prevStatus != in.Status && in.Status != "received" {
		go s.notifyApplicationStatus(clientID(c).String(), applicant, kind, in.Status, in.Note)
	}
	return c.JSON(fiber.Map{"ok": true})
}

var applicationLabels = map[string]string{
	"agent_exam":  "สมัครสอบตัวแทน",
	"fa_prime":    "สมัครเข้าโครงการ FA Prime",
	"fa_standard": "สมัครเข้าโครงการ FA Standard",
	"ic_course":   "สมัครเรียน IC license",
	"ic_exam":     "สมัครสอบ IC license",
}

func applicationTypeFromText(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))

	switch t {
	case "สมัครสอบตัวแทน", "สมัครสอบใบอนุญาตตัวแทน":
		return "agent_exam"
	case "สมัครเข้าโครงการ fa prime", "fa prime":
		return "fa_prime"
	case "สมัครเข้าโครงการ fa standard", "fa standard":
		return "fa_standard"
	case "สมัครเรียน ic license", "สมัครเรียน ic":
		return "ic_course"
	case "สมัครสอบ ic license", "สมัครสอบ ic":
		return "ic_exam"
	}

	return ""
}

func (s *Server) submitApplication(
	ctx context.Context,
	clientID string,
	userID string,
	u secUser,
	appType string,
) []string {
	name := ""

	if u.memberID != nil {
		_ = s.db.QueryRow(
			ctx,
			`SELECT COALESCE(name,'') FROM members WHERE id=$1`,
			*u.memberID,
		).Scan(&name)
	} else {
		_ = s.db.QueryRow(
			ctx,
			`SELECT COALESCE(owner_name,'') FROM clients WHERE id=$1`,
			clientID,
		).Scan(&name)
	}

	// ตาราง applications เดิมบังคับ member_id แต่ผู้สมัครบางคนอาจไม่มี member_id
	// migration 010 จะปรับ member_id ให้รองรับ NULL
	var memberID any
	if u.memberID != nil {
		memberID = *u.memberID
	}

	_, err := s.db.Exec(
		ctx,
		`INSERT INTO applications (
		     client_id,
		     member_id,
		     applicant_line_user_id,
		     applicant_name,
		     application_type
		 )
		 VALUES ($1,$2,$3,$4,$5)`,
		clientID,
		memberID,
		userID,
		name,
		appType,
	)
	if err != nil {
		return []string{msgSecError}
	}

	return []string{
		"รับคำขอ " + applicationLabels[appType] +
			" แล้วค่ะ หัวหน้าทีมจะตรวจสอบและอัปเดตสถานะให้ สามารถติดตามได้จากเมนู Application",
	}
}

// -----------------------------------------------------------------------------
// Sales Campaign
// -----------------------------------------------------------------------------

func (s *Server) campaignsReply(ctx context.Context, clientID string) []string {
	rows, err := s.db.Query(
		ctx,
		`SELECT title,description,url,starts_at,ends_at
		 FROM sales_campaigns
		 WHERE client_id=$1 AND status='active'
		 ORDER BY COALESCE(starts_at,created_at) DESC
		 LIMIT 20`,
		clientID,
	)
	if err != nil {
		return []string{msgSecError}
	}
	defer rows.Close()

	var b strings.Builder
	b.WriteString("Sales Campaign")
	n := 0

	for rows.Next() {
		var title, desc, url string
		var start, end *time.Time

		if err := rows.Scan(&title, &desc, &url, &start, &end); err != nil {
			return []string{msgSecError}
		}

		n++
		fmt.Fprintf(&b, "\n\n%d. %s", n, title)

		if desc != "" {
			b.WriteString("\n" + desc)
		}
		if start != nil {
			b.WriteString("\nเริ่ม: " + start.In(thaiTZ).Format("02/01/2006"))
		}
		if end != nil {
			b.WriteString("\nสิ้นสุด: " + end.In(thaiTZ).Format("02/01/2006"))
		}
		if url != "" {
			b.WriteString("\n" + url)
		}
	}

	if err := rows.Err(); err != nil {
		return []string{msgSecError}
	}
	if n == 0 {
		return []string{msgSecCampaignEmpty}
	}

	return []string{clip(b.String())}
}

// -----------------------------------------------------------------------------
// Training
// -----------------------------------------------------------------------------

func (s *Server) trainingReply(ctx context.Context, clientID string) []string {
	rows, err := s.db.Query(
		ctx,
		`SELECT title,description,url,starts_at,ends_at
		 FROM training_items
		 WHERE client_id=$1 AND status='active'
		 ORDER BY COALESCE(starts_at,created_at) DESC
		 LIMIT 20`,
		clientID,
	)
	if err != nil {
		return []string{msgSecError}
	}
	defer rows.Close()

	var b strings.Builder
	b.WriteString("Training / หลักสูตรอบรม")
	n := 0

	for rows.Next() {
		var title, desc, url string
		var start, end *time.Time

		if err := rows.Scan(&title, &desc, &url, &start, &end); err != nil {
			return []string{msgSecError}
		}

		n++
		fmt.Fprintf(&b, "\n\n%d. %s", n, title)

		if desc != "" {
			b.WriteString("\n" + desc)
		}
		if start != nil {
			b.WriteString("\nเริ่ม: " + start.In(thaiTZ).Format("02/01/2006"))
		}
		if end != nil {
			b.WriteString("\nสิ้นสุด: " + end.In(thaiTZ).Format("02/01/2006"))
		}
		if url != "" {
			b.WriteString("\n" + url)
		}
	}

	if err := rows.Err(); err != nil {
		return []string{msgSecError}
	}
	if n == 0 {
		return []string{msgSecTrainingEmpty}
	}

	return []string{clip(b.String())}
}

// -----------------------------------------------------------------------------
// Application status reply for LINE
// -----------------------------------------------------------------------------

func (s *Server) applicationsReply(ctx context.Context, clientID, userID string) []string {
	rows, err := s.db.Query(
		ctx,
		`SELECT application_type,status,created_at,note
		 FROM applications
		 WHERE client_id=$1 AND applicant_line_user_id=$2
		 ORDER BY created_at DESC
		 LIMIT 10`,
		clientID,
		userID,
	)
	if err != nil {
		return []string{msgSecError}
	}
	defer rows.Close()

	var b strings.Builder
	b.WriteString(msgSecApplicationHelp)

	n := 0
	statusLabel := map[string]string{
		"received":  "รับเรื่อง",
		"reviewing": "กำลังตรวจ",
		"approved":  "ผ่าน",
		"rejected":  "ไม่ผ่าน",
	}

	for rows.Next() {
		var typ, status, note string
		var created time.Time

		if err := rows.Scan(&typ, &status, &created, &note); err != nil {
			return []string{msgSecError}
		}

		n++
		label := applicationLabels[typ]
		if label == "" {
			label = typ
		}

		statusText := statusLabel[status]
		if statusText == "" {
			statusText = status
		}

		fmt.Fprintf(
			&b,
			"\n\n%d. %s\nสถานะ: %s\nวันที่ยื่น: %s",
			n,
			label,
			statusText,
			created.In(thaiTZ).Format("02/01/2006 15:04"),
		)

		if note != "" {
			b.WriteString("\nหมายเหตุ: " + note)
		}
	}

	if err := rows.Err(); err != nil {
		return []string{msgSecError}
	}

	if n > 0 {
		b.WriteString("\n\nรายการล่าสุดของคุณแสดงไว้ด้านบนค่ะ")
	}

	return []string{clip(b.String())}
}

// -----------------------------------------------------------------------------
// Appointments
// -----------------------------------------------------------------------------

type appointmentItem struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Kind        string    `json:"kind"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	URL         string    `json:"url"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	Capacity    *int      `json:"capacity"`
	Registered  int       `json:"registered"`
	CreatedAt   time.Time `json:"created_at"`
}

type appointmentInput struct {
	Kind        string    `json:"kind"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	URL         string    `json:"url"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	Capacity    *int      `json:"capacity"`
}

func (in *appointmentInput) clean() error {
	in.Kind = strings.TrimSpace(in.Kind)
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.URL = strings.TrimSpace(in.URL)

	if in.Kind != "leader_slot" && in.Kind != "team_event" {
		return errors.New("ประเภทนัดหมายไม่ถูกต้อง")
	}
	if in.Title == "" || len([]rune(in.Title)) > 200 {
		return errors.New("กรุณากรอกชื่อรายการ ไม่เกิน 200 ตัวอักษร")
	}
	if in.Description != "" && len([]rune(in.Description)) > maxMenuText {
		return errors.New("รายละเอียดต้องไม่เกิน 2,000 ตัวอักษร")
	}
	if in.URL != "" {
		if err := checkDocURL(in.URL); err != nil {
			return err
		}
	}
	if in.StartsAt.IsZero() || in.EndsAt.IsZero() || !in.EndsAt.After(in.StartsAt) {
		return errors.New("กรุณาระบุเวลาเริ่มและเวลาสิ้นสุดให้ถูกต้อง")
	}
	if in.Capacity != nil && *in.Capacity < 1 {
		return errors.New("จำนวนผู้เข้าร่วมต้องมากกว่า 0")
	}

	if in.Kind == "leader_slot" {
		one := 1
		in.Capacity = &one
	}

	return nil
}

func (s *Server) listAppointments(c *fiber.Ctx) error {
	rows, err := s.db.Query(
		c.Context(),
		`SELECT e.id::text,
		        e.event_code,
		        e.kind,
		        e.title,
		        e.description,
		        e.url,
		        e.starts_at,
		        e.ends_at,
		        e.capacity,
		        e.created_at,
		        (SELECT count(*)
		         FROM appointment_rsvps r
		         WHERE r.event_id=e.id AND r.status='registered')
		 FROM appointment_events e
		 WHERE e.client_id=$1
		 ORDER BY e.starts_at DESC
		 LIMIT 500`,
		clientID(c),
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	out := []appointmentItem{}
	for rows.Next() {
		var x appointmentItem
		if err := rows.Scan(
			&x.ID,
			&x.Code,
			&x.Kind,
			&x.Title,
			&x.Description,
			&x.URL,
			&x.StartsAt,
			&x.EndsAt,
			&x.Capacity,
			&x.CreatedAt,
			&x.Registered,
		); err != nil {
			return err
		}
		out = append(out, x)
	}

	if err := rows.Err(); err != nil {
		return err
	}

	return c.JSON(out)
}

func (s *Server) createAppointment(c *fiber.Ctx) error {
	var in appointmentInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(400, "invalid body")
	}
	if err := in.clean(); err != nil {
		return fiber.NewError(400, err.Error())
	}

	code, err := newInviteCode()
	if err != nil {
		return err
	}

	var id string
	err = s.db.QueryRow(
		c.Context(),
		`INSERT INTO appointment_events(
		     client_id,event_code,kind,title,description,url,
		     starts_at,ends_at,capacity
		 )
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 RETURNING id::text`,
		clientID(c),
		code,
		in.Kind,
		in.Title,
		in.Description,
		in.URL,
		in.StartsAt,
		in.EndsAt,
		in.Capacity,
	).Scan(&id)
	if err != nil {
		return err
	}

	s.auditClient(c.Context(), clientID(c).String(), "appointment_created", in.Title)
	return c.Status(201).JSON(fiber.Map{
		"id":   id,
		"code": code,
	})
}

func (s *Server) deleteAppointment(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(400, "invalid id")
	}
	title := s.lookupText(c.Context(), `SELECT title FROM appointment_events WHERE client_id=$1 AND id=$2`, clientID(c), id)

	tag, err := s.db.Exec(
		c.Context(),
		`DELETE FROM appointment_events WHERE client_id=$1 AND id=$2`,
		clientID(c),
		id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(404, "not found")
	}

	s.auditClient(c.Context(), clientID(c).String(), "appointment_deleted", title)
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) appointmentsReply(ctx context.Context, clientID, userID string) []string {
	rows, err := s.db.Query(
		ctx,
		`SELECT e.event_code,
		        e.kind,
		        e.title,
		        e.starts_at,
		        e.ends_at,
		        e.capacity,
		        (SELECT count(*)
		         FROM appointment_rsvps r
		         WHERE r.event_id=e.id AND r.status='registered'),
		        EXISTS(
		            SELECT 1
		            FROM appointment_rsvps r
		            WHERE r.event_id=e.id
		              AND r.line_user_id=$2
		              AND r.status='registered'
		        )
		 FROM appointment_events e
		 WHERE e.client_id=$1 AND e.ends_at>now()
		 ORDER BY e.starts_at
		 LIMIT 20`,
		clientID,
		userID,
	)
	if err != nil {
		return []string{msgSecError}
	}
	defer rows.Close()

	var b strings.Builder
	b.WriteString("นัดหมาย / Events")
	n := 0

	for rows.Next() {
		var code, kind, title string
		var start, end time.Time
		var capacity *int
		var count int
		var registered bool

		if err := rows.Scan(
			&code,
			&kind,
			&title,
			&start,
			&end,
			&capacity,
			&count,
			&registered,
		); err != nil {
			return []string{msgSecError}
		}

		n++
		label := "Event"
		action := "เข้าร่วม "

		if kind == "leader_slot" {
			label = "นัดหมายกับหัวหน้า"
			action = "จอง "
		}

		fmt.Fprintf(
			&b,
			"\n\n%d. %s\n%s\n%s - %s\nรหัส: %s",
			n,
			label,
			title,
			start.In(thaiTZ).Format("02/01/2006 15:04"),
			end.In(thaiTZ).Format("15:04"),
			code,
		)

		if capacity != nil {
			fmt.Fprintf(&b, "\nผู้ลงทะเบียน: %d/%d", count, *capacity)
		} else {
			fmt.Fprintf(&b, "\nผู้ลงทะเบียน: %d คน", count)
		}

		if registered {
			b.WriteString("\nสถานะของคุณ: ลงทะเบียนแล้ว")
		} else {
			b.WriteString("\nพิมพ์ " + action + code + " เพื่อลงทะเบียน")
		}
	}

	if err := rows.Err(); err != nil {
		return []string{msgSecError}
	}

	if n == 0 {
		return []string{"ยังไม่มีนัดหมายหรือ Event ที่กำลังจะมาถึงค่ะ"}
	}

	b.WriteString("\n\nหากต้องการยกเลิกการจอง พิมพ์ ยกเลิกนัด รหัส")
	return []string{clip(b.String())}
}

func (s *Server) appointmentAction(ctx context.Context, clientID, userID, command string) []string {
	parts := strings.Fields(command)
	if len(parts) != 2 {
		return nil
	}

	action := parts[0]
	code := strings.ToUpper(parts[1])

	if action != "จอง" && action != "เข้าร่วม" && action != "ยกเลิกนัด" {
		return nil
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return []string{msgSecError}
	}
	defer tx.Rollback(ctx)

	var eventID, kind, title string
	var capacity *int

	err = tx.QueryRow(
		ctx,
		`SELECT id::text,kind,title,capacity
		 FROM appointment_events
		 WHERE client_id=$1 AND event_code=$2 AND ends_at>now()
		 FOR UPDATE`,
		clientID,
		code,
	).Scan(&eventID, &kind, &title, &capacity)
	if err != nil {
		return []string{"ไม่พบรหัสนัดหมาย หรือรายการนี้หมดเวลาแล้วค่ะ"}
	}

	if (action == "จอง" && kind != "leader_slot") ||
		(action == "เข้าร่วม" && kind != "team_event") {
		return []string{"รูปแบบการลงทะเบียนไม่ตรงกับรายการค่ะ เปิดเมนู Appointment เพื่อดูคำสั่งที่ถูกต้อง"}
	}

	if action == "ยกเลิกนัด" {
		tag, e := tx.Exec(
			ctx,
			`UPDATE appointment_rsvps
			 SET status='cancelled',updated_at=now()
			 WHERE event_id=$1
			   AND line_user_id=$2
			   AND status='registered'`,
			eventID,
			userID,
		)
		if e != nil {
			return []string{msgSecError}
		}
		if tag.RowsAffected() == 0 {
			return []string{"ไม่พบการจองที่ยังใช้งานอยู่ค่ะ"}
		}

		if e = tx.Commit(ctx); e != nil {
			return []string{msgSecError}
		}

		return []string{"ยกเลิกการลงทะเบียน " + title + " เรียบร้อยแล้วค่ะ"}
	}

	var existing bool
	if err = tx.QueryRow(
		ctx,
		`SELECT EXISTS(
		     SELECT 1
		     FROM appointment_rsvps
		     WHERE event_id=$1
		       AND line_user_id=$2
		       AND status='registered'
		 )`,
		eventID,
		userID,
	).Scan(&existing); err != nil {
		return []string{msgSecError}
	}

	if existing {
		return []string{"คุณลงทะเบียนรายการนี้ไว้แล้วค่ะ"}
	}

	var count int
	if err = tx.QueryRow(
		ctx,
		`SELECT count(*)
		 FROM appointment_rsvps
		 WHERE event_id=$1 AND status='registered'`,
		eventID,
	).Scan(&count); err != nil {
		return []string{msgSecError}
	}

	if capacity != nil && count >= *capacity {
		return []string{"ขออภัยค่ะ รายการนี้เต็มแล้ว"}
	}

	name := ""
	_ = tx.QueryRow(
		ctx,
		`SELECT COALESCE(name,'')
		 FROM members
		 WHERE client_id=$1 AND line_user_id=$2`,
		clientID,
		userID,
	).Scan(&name)

	_, err = tx.Exec(
		ctx,
		`INSERT INTO appointment_rsvps(
		     client_id,event_id,line_user_id,applicant_name
		 )
		 VALUES($1,$2,$3,$4)
		 ON CONFLICT(event_id,line_user_id)
		 DO UPDATE SET
		     status='registered',
		     updated_at=now(),
		     applicant_name=EXCLUDED.applicant_name`,
		clientID,
		eventID,
		userID,
		name,
	)
	if err != nil {
		return []string{msgSecError}
	}

	if err = tx.Commit(ctx); err != nil {
		return []string{msgSecError}
	}

	return []string{"ลงทะเบียน " + title + " เรียบร้อยแล้วค่ะ"}
}
