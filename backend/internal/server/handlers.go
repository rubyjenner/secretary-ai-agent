package server

import (
	"time"

	"github.com/gofiber/fiber/v2"
)

// ---- client-scoped (tenant) handlers: every query filters by client_id ----

type qaItem struct {
	ID       string `json:"id"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Category string `json:"category"`
	Status   string `json:"status"`
}

func (s *Server) listQA(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT id::text, question, answer, category, status
		   FROM qa_items WHERE client_id = $1 ORDER BY updated_at DESC`, clientID(c))
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []qaItem{}
	for rows.Next() {
		var it qaItem
		if err := rows.Scan(&it.ID, &it.Question, &it.Answer, &it.Category, &it.Status); err != nil {
			return err
		}
		items = append(items, it)
	}
	return c.JSON(items)
}

func (s *Server) createQA(c *fiber.Ctx) error {
	var in struct {
		Question string   `json:"question"`
		Answer   string   `json:"answer"`
		Category string   `json:"category"`
		Keywords []string `json:"keywords"`
	}
	if err := c.BodyParser(&in); err != nil || in.Question == "" || in.Answer == "" {
		return fiber.NewError(fiber.StatusBadRequest, "question and answer are required")
	}
	if in.Keywords == nil {
		in.Keywords = []string{}
	}
	var id string
	err := s.db.QueryRow(c.Context(),
		`INSERT INTO qa_items (client_id, question, answer, category, keywords)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id::text`,
		clientID(c), in.Question, in.Answer, in.Category, in.Keywords).Scan(&id)
	if err != nil {
		return err
	}
	// TODO: write audit_log entry (who changed what)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

type unansweredItem struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

// listUnanswered: questions the secretary bot could not answer (open ones, newest first).
// TODO(logic): "resolve" action: the admin turns one into a Q&A.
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

type memberItem struct {
	ID       string  `json:"id"`
	Name     *string `json:"name"`
	Team     *string `json:"team"`
	Position *string `json:"position"`
	Status   string  `json:"status"`
}

// listMembers: people who joined this client's secretary OA with an invite code.
// TODO(logic): pending approvals, if the partner wants approval.
func (s *Server) listMembers(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT m.id::text, m.name, t.name, m.position, m.status
		   FROM members m LEFT JOIN teams t ON t.id = m.team_id AND t.client_id = m.client_id
		  WHERE m.client_id = $1 ORDER BY m.status, m.name NULLS LAST LIMIT 500`, clientID(c))
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []memberItem{}
	for rows.Next() {
		var it memberItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Team, &it.Position, &it.Status); err != nil {
			return err
		}
		items = append(items, it)
	}
	return c.JSON(items)
}
