package server

import "github.com/gofiber/fiber/v2"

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

func (s *Server) listUnanswered(c *fiber.Ctx) error {
	// TODO(logic): questions the bot could not answer; admin turns one into a Q&A.
	return c.JSON([]any{})
}

func (s *Server) listMembers(c *fiber.Ctx) error {
	// TODO(logic): members of this client's teams (+ pending approvals if the partner wants approval).
	return c.JSON([]any{})
}

// ---- platform handlers: platform admin only ----

func (s *Server) listRequests(c *fiber.Ctx) error {
	// TODO(logic): service requests from OA #1 (received / awaiting_payment / paid / creating_oa / ready).
	return c.JSON([]any{})
}

func (s *Server) listClients(c *fiber.Ctx) error {
	// TODO(logic): all clients with package + LINE OA status.
	return c.JSON([]any{})
}
