package server

import (
	"crypto/rand"
	"errors"
	"math/big"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Public (no login) endpoints for the storefront: browse packages, request the
// service, track a request. Rate limited in server.go.

// No 0/O/1/I so codes are easy to read out and type.
const codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

func newRequestCode() (string, error) {
	b := make([]byte, 6)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeAlphabet))))
		if err != nil {
			return "", err
		}
		b[i] = codeAlphabet[n.Int64()]
	}
	return string(b), nil
}

type packageDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceSatang int64  `json:"price_satang"`
	MaxMembers  *int   `json:"max_members"`
}

func (s *Server) listPackages(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT id::text, name, description, price_satang, max_members
		   FROM packages WHERE active ORDER BY sort, price_satang`)
	if err != nil {
		return err
	}
	defer rows.Close()

	out := []packageDTO{}
	for rows.Next() {
		var p packageDTO
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.PriceSatang, &p.MaxMembers); err != nil {
			return err
		}
		out = append(out, p)
	}
	return c.JSON(out)
}

type requestInput struct {
	Name            string `json:"name"`
	OwnerName       string `json:"owner_name"`
	OwnerEmail      string `json:"owner_email"`
	ExpectedMembers int    `json:"expected_members"`
	PackageID       string `json:"package_id"`
	Consent         bool   `json:"consent"`
}

// createRequest records a service request. The client starts at "awaiting_payment":
// there is no approval step (the boss's decision); a person only steps in for special cases.
func (s *Server) createRequest(c *fiber.Ctx) error {
	var in requestInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	in.Name = strings.TrimSpace(in.Name)
	in.OwnerName = strings.TrimSpace(in.OwnerName)
	in.OwnerEmail = strings.TrimSpace(in.OwnerEmail)
	if in.Name == "" || in.OwnerName == "" || in.OwnerEmail == "" || in.PackageID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "name, owner_name, owner_email and package_id are required")
	}
	if !in.Consent {
		return fiber.NewError(fiber.StatusBadRequest, "consent (PDPA) is required")
	}
	if _, err := uuid.Parse(in.PackageID); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid package_id")
	}
	if in.ExpectedMembers < 1 {
		in.ExpectedMembers = 1
	}

	ctx := c.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var price int64
	err = tx.QueryRow(ctx, `SELECT price_satang FROM packages WHERE id = $1 AND active`, in.PackageID).Scan(&price)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusBadRequest, "package not available")
	}
	if err != nil {
		return err
	}

	code, err := newRequestCode()
	if err != nil {
		return err
	}
	var id string
	err = tx.QueryRow(ctx,
		`INSERT INTO clients (name, package_id, status, owner_name, owner_email, expected_members,
		                      consent_at, consent_version, request_code)
		 VALUES ($1, $2, 'awaiting_payment', $3, $4, $5, now(), 'v0-draft', $6)
		 RETURNING id::text`,
		in.Name, in.PackageID, in.OwnerName, in.OwnerEmail, in.ExpectedMembers, code).Scan(&id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO payments (client_id, amount_satang, status) VALUES ($1, $2, 'pending')`, id, price); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_log (client_id, actor, action) VALUES ($1, 'requester', 'request_created')`, id); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"id":            id,
		"request_code":  code,
		"status":        "awaiting_payment",
		"amount_satang": price,
	})
}

// requestStatus lets a requester follow their request by its code.
func (s *Server) requestStatus(c *fiber.Ctx) error {
	code := strings.ToUpper(c.Params("code"))
	if len(code) != 6 {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}

	var name, status string
	var pkg, basicID *string
	var amount int64
	err := s.db.QueryRow(c.Context(),
		`SELECT c.name, c.status, p.name, COALESCE(p.price_satang, 0), lc.basic_id
		   FROM clients c
		   LEFT JOIN packages p ON p.id = c.package_id
		   LEFT JOIN line_channels lc ON lc.client_id = c.id AND lc.kind = 'client'
		  WHERE c.request_code = $1`, code).Scan(&name, &status, &pkg, &amount, &basicID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"name":          name,
		"status":        status,
		"package":       pkg,
		"amount_satang": amount,
		"basic_id":      basicID,
	})
}

// devPay simulates the payment gateway confirming a payment. Dev only.
func (s *Server) devPay(c *fiber.Ctx) error {
	if s.cfg.AppEnv != "dev" {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	ctx := c.Context()
	code := strings.ToUpper(c.Params("code"))

	var id string
	err := s.db.QueryRow(ctx, `SELECT id::text FROM clients WHERE request_code = $1`, code).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	if err != nil {
		return err
	}
	if err := s.markPaid(ctx, id); err != nil {
		return err
	}
	var status string
	if err := s.db.QueryRow(ctx, `SELECT status FROM clients WHERE id = $1`, id).Scan(&status); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"status": status})
}
