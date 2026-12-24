package server

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ---- client-scoped (tenant) handlers: every query filters by client_id ----

const (
	maxCategoryRunes = 50
	maxKeywordRunes  = 50
	maxKeywords      = 20
)

type qaItem struct {
	ID       string   `json:"id"`
	Question string   `json:"question"`
	Answer   string   `json:"answer"`
	Category string   `json:"category"`
	Keywords []string `json:"keywords"`
	Status   string   `json:"status"`
}

// qaInput is what the admin sends when adding or changing a Q&A.
type qaInput struct {
	Question string   `json:"question"`
	Answer   string   `json:"answer"`
	Category string   `json:"category"`
	Keywords []string `json:"keywords"`
	Status   string   `json:"status"` // only used when editing: "active" or "paused"
}

// clean trims the input and checks the limits (the limits match what the bot can send back).
func (in *qaInput) clean() error {
	in.Question = strings.TrimSpace(in.Question)
	in.Answer = strings.TrimSpace(in.Answer)
	in.Category = strings.TrimSpace(in.Category)
	if in.Question == "" || in.Answer == "" {
		return errors.New("ต้องกรอกทั้งคำถามและคำตอบ")
	}
	if len([]rune(in.Question)) > maxQuestionRunes {
		return errors.New("คำถามยาวเกินไป")
	}
	if len([]rune(in.Answer)) > maxReplyRunes {
		return errors.New("คำตอบยาวเกินไป")
	}
	if len([]rune(in.Category)) > maxCategoryRunes {
		return errors.New("หมวดยาวเกินไป")
	}
	kws := []string{}
	seen := map[string]bool{}
	for _, k := range in.Keywords {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			continue
		}
		if len([]rune(k)) > maxKeywordRunes {
			return errors.New("คีย์เวิร์ดยาวเกินไป")
		}
		seen[k] = true
		kws = append(kws, k)
	}
	if len(kws) > maxKeywords {
		return errors.New("คีย์เวิร์ดมากเกินไป")
	}
	in.Keywords = kws
	return nil
}

func (s *Server) listQA(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT id::text, question, answer, category, keywords, status
		   FROM qa_items WHERE client_id = $1 ORDER BY updated_at DESC`, clientID(c))
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []qaItem{}
	for rows.Next() {
		var it qaItem
		if err := rows.Scan(&it.ID, &it.Question, &it.Answer, &it.Category, &it.Keywords, &it.Status); err != nil {
			return err
		}
		if it.Keywords == nil {
			it.Keywords = []string{}
		}
		items = append(items, it)
	}
	return c.JSON(items)
}

func (s *Server) createQA(c *fiber.Ctx) error {
	var in qaInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if err := in.clean(); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	var id string
	err := s.db.QueryRow(c.Context(),
		`INSERT INTO qa_items (client_id, question, answer, category, keywords)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id::text`,
		clientID(c), in.Question, in.Answer, in.Category, in.Keywords).Scan(&id)
	if err != nil {
		return err
	}
	s.auditClient(c.Context(), clientID(c).String(), "qa_created", id)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// updateQA changes a Q&A of THIS client (the client_id filter makes another client's id a 404).
func (s *Server) updateQA(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var in qaInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if err := in.clean(); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if in.Status != "active" && in.Status != "paused" {
		return fiber.NewError(fiber.StatusBadRequest, "invalid status")
	}
	tag, err := s.db.Exec(c.Context(),
		`UPDATE qa_items SET question = $3, answer = $4, category = $5, keywords = $6, status = $7, updated_at = now()
		  WHERE id = $1 AND client_id = $2`,
		id, clientID(c), in.Question, in.Answer, in.Category, in.Keywords, in.Status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	s.auditClient(c.Context(), clientID(c).String(), "qa_updated", id)
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) deleteQA(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	tag, err := s.db.Exec(c.Context(), `DELETE FROM qa_items WHERE id = $1 AND client_id = $2`, id, clientID(c))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	s.auditClient(c.Context(), clientID(c).String(), "qa_deleted", id)
	return c.JSON(fiber.Map{"ok": true})
}

type unansweredItem struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

// listUnanswered: questions the secretary bot could not answer (open ones, newest first).
func (s *Server) listUnanswered(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT id::text, text, created_at FROM qa_unanswered
		  WHERE client_id = $1 AND NOT resolved ORDER BY created_at DESC LIMIT 200`, clientID(c))
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []unansweredItem{}
	for rows.Next() {
		var it unansweredItem
		if err := rows.Scan(&it.ID, &it.Text, &it.CreatedAt); err != nil {
			return err
		}
		items = append(items, it)
	}
	return c.JSON(items)
}

// convertUnanswered turns an unanswered question into a Q&A and marks it resolved, in one
// transaction. The admin supplies the answer (and may reword the question).
func (s *Server) convertUnanswered(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var in qaInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if err := in.clean(); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	ctx := c.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var resolvedID string
	err = tx.QueryRow(ctx,
		`UPDATE qa_unanswered SET resolved = true
		  WHERE id = $1 AND client_id = $2 AND NOT resolved RETURNING id::text`, id, clientID(c)).Scan(&resolvedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	if err != nil {
		return err
	}
	var qaID string
	if err := tx.QueryRow(ctx,
		`INSERT INTO qa_items (client_id, question, answer, category, keywords)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id::text`,
		clientID(c), in.Question, in.Answer, in.Category, in.Keywords).Scan(&qaID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.auditClient(ctx, clientID(c).String(), "qa_from_unanswered", qaID)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": qaID})
}

// dismissUnanswered marks a question as not needing a Q&A.
func (s *Server) dismissUnanswered(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	tag, err := s.db.Exec(c.Context(),
		`UPDATE qa_unanswered SET resolved = true WHERE id = $1 AND client_id = $2 AND NOT resolved`, id, clientID(c))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	return c.JSON(fiber.Map{"ok": true})
}

type memberItem struct {
	ID       string  `json:"id"`
	Name     *string `json:"name"`
	Team     *string `json:"team"`
	Position *string `json:"position"`
	Status   string  `json:"status"`
	IsAdmin  bool    `json:"is_admin"` // co-admin ("ผู้ดูแลร่วม")
}

// listMembers: people who joined this client's secretary OA with an invite code.
// TODO(logic): pending approvals, if the partner wants approval.
func (s *Server) listMembers(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT m.id::text, m.name, t.name, m.position, m.status, m.is_admin
		   FROM members m LEFT JOIN teams t ON t.id = m.team_id AND t.client_id = m.client_id
		  WHERE m.client_id = $1 ORDER BY m.status, m.name NULLS LAST LIMIT 500`, clientID(c))
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []memberItem{}
	for rows.Next() {
		var it memberItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Team, &it.Position, &it.Status, &it.IsAdmin); err != nil {
			return err
		}
		items = append(items, it)
	}
	return c.JSON(items)
}

// setMemberStatus lets the owner switch a member off (they stay in the list but the bot
// refuses them, and a new invite code does not bring them back) or on again.
func (s *Server) setMemberStatus(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&in); err != nil || (in.Status != "active" && in.Status != "disabled") {
		return fiber.NewError(fiber.StatusBadRequest, "status must be active or disabled")
	}
	// Switching a member off also takes the co-admin flag away, so turning them on again later
	// never silently gives the web access back. A co-admin cannot touch another co-admin.
	tag, err := s.db.Exec(c.Context(),
		`UPDATE members SET status = $3, is_admin = CASE WHEN $3 = 'disabled' THEN false ELSE is_admin END
		  WHERE id = $1 AND client_id = $2 AND ($4 OR NOT is_admin)`,
		id, clientID(c), in.Status, isOwnerSession(c))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	s.auditClient(c.Context(), clientID(c).String(), "member_"+in.Status, id)
	return c.JSON(fiber.Map{"ok": true})
}

// setMemberAdmin: the owner makes an active member a co-admin ("ผู้ดูแลร่วม") or takes it away.
// Route is owner-only (requireOwnerSession). A co-admin can open the team web page like the owner,
// but cannot create co-admins or invite members.
func (s *Server) setMemberAdmin(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var in struct {
		IsAdmin *bool `json:"is_admin"`
	}
	if err := c.BodyParser(&in); err != nil || in.IsAdmin == nil {
		return fiber.NewError(fiber.StatusBadRequest, "is_admin must be true or false")
	}
	// Only an active member can be made co-admin; removing the flag always works.
	tag, err := s.db.Exec(c.Context(),
		`UPDATE members SET is_admin = $3 WHERE id = $1 AND client_id = $2 AND (NOT $3 OR status = 'active')`,
		id, clientID(c), *in.IsAdmin)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "ไม่พบสมาชิก หรือสมาชิกยังไม่ได้เปิดใช้งาน")
	}
	action := "coadmin_off"
	if *in.IsAdmin {
		action = "coadmin_on"
	}
	s.auditClient(c.Context(), clientID(c).String(), action, id)
	return c.JSON(fiber.Map{"ok": true})
}
