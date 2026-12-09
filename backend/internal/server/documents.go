package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Document library, two layers (see migrations/008_documents.sql):
//   - central_documents: kept by the platform team (admin), shared by every client
//   - client_documents:  one client's library; the owner pulls central documents in, adds
//     their own links, and removes either from their own library only.
//
// Links only for now (no file upload): a stored file needs a storage and security design.
// Only http(s) links are accepted, because the bot sends them as text and the web opens them.

const (
	maxDocTitleRunes = 200
	maxDocURLRunes   = 2000
	maxDocsPerClient = 200
	maxBotDocLines   = 40

	msgSecDocsEmpty = "ยังไม่มีเอกสารในคลังของทีมค่ะ ผู้ดูแลทีมเพิ่มได้ที่หน้าเว็บ (พิมพ์ \"เข้าเว็บ\")"
	msgSecDocsHead  = "คลังเอกสาร"
)

type docInput struct {
	Title    string `json:"title"`
	URL      string `json:"url"`
	Category string `json:"category"`
}

// clean trims the input and checks the limits and the link.
func (in *docInput) clean() error {
	in.Title = strings.TrimSpace(in.Title)
	in.URL = strings.TrimSpace(in.URL)
	in.Category = strings.TrimSpace(in.Category)
	if in.Title == "" || in.URL == "" {
		return errors.New("ต้องกรอกทั้งชื่อเอกสารและลิงก์")
	}
	if len([]rune(in.Title)) > maxDocTitleRunes {
		return errors.New("ชื่อเอกสารยาวเกินไป")
	}
	if len([]rune(in.Category)) > maxCategoryRunes {
		return errors.New("หมวดยาวเกินไป")
	}
	if err := checkDocURL(in.URL); err != nil {
		return err
	}
	return nil
}

// checkDocURL accepts only absolute http(s) links without spaces or control characters.
func checkDocURL(raw string) error {
	if len([]rune(raw)) > maxDocURLRunes {
		return errors.New("ลิงก์ยาวเกินไป")
	}
	for _, r := range raw {
		if r <= ' ' || r == 0x7f {
			return errors.New("ลิงก์ต้องไม่มีช่องว่างหรืออักขระควบคุม")
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("ลิงก์ต้องขึ้นต้นด้วย https:// หรือ http://")
	}
	return nil
}

type docItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Category string `json:"category"`
	// FromCentral is true when the row is a central document pulled into the library.
	FromCentral bool `json:"from_central"`
}

// ---------------- platform (admin): the central library ----------------

type centralDocItem struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Category  string    `json:"category"`
	UpdatedAt time.Time `json:"updated_at"`
	// UsedBy is how many clients have pulled this document into their library.
	UsedBy int `json:"used_by"`
}

func (s *Server) listCentralDocs(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT d.id::text, d.title, d.url, d.category, d.updated_at,
		        (SELECT count(*) FROM client_documents cd WHERE cd.central_id = d.id)
		   FROM central_documents d ORDER BY d.category, d.title LIMIT 500`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []centralDocItem{}
	for rows.Next() {
		var it centralDocItem
		if err := rows.Scan(&it.ID, &it.Title, &it.URL, &it.Category, &it.UpdatedAt, &it.UsedBy); err != nil {
			return err
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) createCentralDoc(c *fiber.Ctx) error {
	var in docInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if err := in.clean(); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	var id string
	if err := s.db.QueryRow(c.Context(),
		`INSERT INTO central_documents (title, url, category) VALUES ($1, $2, $3) RETURNING id::text`,
		in.Title, in.URL, in.Category).Scan(&id); err != nil {
		return err
	}
	s.auditPlatform(c.Context(), "central_doc_created", id)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

func (s *Server) updateCentralDoc(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var in docInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if err := in.clean(); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	tag, err := s.db.Exec(c.Context(),
		`UPDATE central_documents SET title = $2, url = $3, category = $4, updated_at = now() WHERE id = $1`,
		id, in.Title, in.URL, in.Category)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	s.auditPlatform(c.Context(), "central_doc_updated", id)
	return c.JSON(fiber.Map{"ok": true})
}

// deleteCentralDoc removes the document and, with it, the references in client libraries.
func (s *Server) deleteCentralDoc(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	tag, err := s.db.Exec(c.Context(), `DELETE FROM central_documents WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	s.auditPlatform(c.Context(), "central_doc_deleted", id)
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) auditPlatform(ctx context.Context, action, target string) {
	if _, err := s.db.Exec(ctx,
		`INSERT INTO audit_log (actor, action, target) VALUES ('platform_admin', $1, $2)`, action, target); err != nil {
		log.Printf("audit log: %v", err)
	}
}

// ---------------- client (owner): the team library ----------------

// queryClientDocs returns the library of one client. Central references read the live
// title/url/category of the central document.
func (s *Server) queryClientDocs(ctx context.Context, clientID string) ([]docItem, error) {
	rows, err := s.db.Query(ctx,
		`SELECT cd.id::text,
		        COALESCE(d.title, cd.title), COALESCE(d.url, cd.url), COALESCE(d.category, cd.category),
		        cd.central_id IS NOT NULL
		   FROM client_documents cd
		   LEFT JOIN central_documents d ON d.id = cd.central_id
		  WHERE cd.client_id = $1
		  ORDER BY COALESCE(d.category, cd.category), COALESCE(d.title, cd.title) LIMIT 500`, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []docItem{}
	for rows.Next() {
		var it docItem
		if err := rows.Scan(&it.ID, &it.Title, &it.URL, &it.Category, &it.FromCentral); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Server) listClientDocs(c *fiber.Ctx) error {
	out, err := s.queryClientDocs(c.Context(), clientID(c).String())
	if err != nil {
		return err
	}
	return c.JSON(out)
}

type centralChoice struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Category string `json:"category"`
	// Imported is true when this client already pulled the document in.
	Imported bool `json:"imported"`
}

// listCentralForClient shows the central library to an owner, marking what is already pulled in.
func (s *Server) listCentralForClient(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT d.id::text, d.title, d.url, d.category,
		        EXISTS (SELECT 1 FROM client_documents cd WHERE cd.client_id = $1 AND cd.central_id = d.id)
		   FROM central_documents d ORDER BY d.category, d.title LIMIT 500`, clientID(c))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []centralChoice{}
	for rows.Next() {
		var it centralChoice
		if err := rows.Scan(&it.ID, &it.Title, &it.URL, &it.Category, &it.Imported); err != nil {
			return err
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(out)
}

// importCentralDoc pulls one central document into the client's library (once).
func (s *Server) importCentralDoc(c *fiber.Ctx) error {
	centralID := c.Params("centralId")
	if _, err := uuid.Parse(centralID); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	ctx := c.Context()
	if err := s.checkDocQuota(ctx, clientID(c).String()); err != nil {
		return err
	}
	var id string
	err := s.db.QueryRow(ctx,
		`INSERT INTO client_documents (client_id, central_id)
		 SELECT $1, d.id FROM central_documents d WHERE d.id = $2
		 ON CONFLICT DO NOTHING
		 RETURNING id::text`, clientID(c), centralID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Either the central document does not exist, or it is already in the library.
		var exists bool
		if qerr := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM central_documents WHERE id = $1)`, centralID).Scan(&exists); qerr != nil {
			return qerr
		}
		if !exists {
			return fiber.NewError(fiber.StatusNotFound, "not found")
		}
		return fiber.NewError(fiber.StatusConflict, "เอกสารนี้อยู่ในคลังของทีมแล้ว")
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fiber.NewError(fiber.StatusConflict, "เอกสารนี้อยู่ในคลังของทีมแล้ว")
		}
		return err
	}
	s.auditClient(ctx, clientID(c).String(), "doc_imported", centralID)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// createClientDoc adds the owner's own link to the team library.
func (s *Server) createClientDoc(c *fiber.Ctx) error {
	var in docInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if err := in.clean(); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	ctx := c.Context()
	if err := s.checkDocQuota(ctx, clientID(c).String()); err != nil {
		return err
	}
	var id string
	if err := s.db.QueryRow(ctx,
		`INSERT INTO client_documents (client_id, title, url, category) VALUES ($1, $2, $3, $4) RETURNING id::text`,
		clientID(c), in.Title, in.URL, in.Category).Scan(&id); err != nil {
		return err
	}
	s.auditClient(ctx, clientID(c).String(), "doc_added", id)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// deleteClientDoc removes a document from THIS client's library only. For a document pulled
// from the central library this only removes the reference; the central document stays.
func (s *Server) deleteClientDoc(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	tag, err := s.db.Exec(c.Context(),
		`DELETE FROM client_documents WHERE id = $1 AND client_id = $2`, id, clientID(c))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	s.auditClient(c.Context(), clientID(c).String(), "doc_removed", id)
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) checkDocQuota(ctx context.Context, clientID string) error {
	var n int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM client_documents WHERE client_id = $1`, clientID).Scan(&n); err != nil {
		return err
	}
	if n >= maxDocsPerClient {
		return fiber.NewError(fiber.StatusConflict, fmt.Sprintf("คลังเอกสารเต็มแล้ว (สูงสุด %d รายการ)", maxDocsPerClient))
	}
	return nil
}

// ---------------- secretary bot: the "Documents" menu ----------------

// documentsReply lists the team library, grouped by category. The owner and every active
// member see the same library. Long libraries are cut at maxBotDocLines lines.
func (s *Server) documentsReply(ctx context.Context, clientID string) []string {
	docs, err := s.queryClientDocs(ctx, clientID)
	if err != nil {
		log.Printf("secretary documents: %v", err)
		return []string{msgSecError}
	}
	if len(docs) == 0 {
		return []string{msgSecDocsEmpty}
	}
	return []string{formatDocs(docs)}
}

// formatDocs builds the text message. Items arrive ordered by category then title.
func formatDocs(docs []docItem) string {
	var b strings.Builder
	b.WriteString(msgSecDocsHead)
	last := "\x00"
	shown := 0
	for _, d := range docs {
		if shown >= maxBotDocLines {
			fmt.Fprintf(&b, "\n\n…และอีก %d รายการ (ผู้ดูแลทีมดูทั้งหมดได้ที่หน้าเว็บ)", len(docs)-shown)
			break
		}
		if d.Category != last {
			last = d.Category
			if d.Category != "" {
				fmt.Fprintf(&b, "\n\n[%s]", d.Category)
			} else {
				b.WriteString("\n")
			}
		}
		fmt.Fprintf(&b, "\n• %s\n%s", d.Title, d.URL)
		shown++
	}
	return clip(b.String())
}
