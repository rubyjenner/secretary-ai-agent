package server

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"math/big"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	qrcode "github.com/skip2/go-qrcode"

	"secretary-ai-agent/backend/internal/promptpay"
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

	id, code, price, err := s.insertRequest(c.Context(), in, "")
	if errors.Is(err, errPackageUnavailable) {
		return fiber.NewError(fiber.StatusBadRequest, "package not available")
	}
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"id":            id,
		"request_code":  code,
		"status":        "awaiting_payment",
		"amount_satang": price,
	})
}

var errPackageUnavailable = errors.New("package not available")

// insertRequest creates the client, its pending payment and the audit entry, then alerts the team.
// Shared by the web form and the sign-up chat. lineUserID is set when the customer is already
// talking to us on LINE (chat sign-up), so there is no separate step to link the account.
func (s *Server) insertRequest(ctx context.Context, in requestInput, lineUserID string) (id, code string, price int64, err error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", "", 0, err
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, `SELECT price_satang FROM packages WHERE id = $1 AND active`, in.PackageID).Scan(&price)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", 0, errPackageUnavailable
	}
	if err != nil {
		return "", "", 0, err
	}

	code, err = newRequestCode()
	if err != nil {
		return "", "", 0, err
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO clients (name, package_id, status, owner_name, owner_email, expected_members,
		                      consent_at, consent_version, request_code, owner_line_user_id)
		 VALUES ($1, $2, 'awaiting_payment', $3, $4, $5, now(), 'v0-draft', $6, NULLIF($7, ''))
		 RETURNING id::text`,
		in.Name, in.PackageID, in.OwnerName, in.OwnerEmail, in.ExpectedMembers, code, lineUserID).Scan(&id)
	if err != nil {
		return "", "", 0, err
	}
	if _, err = tx.Exec(ctx,
		`INSERT INTO payments (client_id, amount_satang, status) VALUES ($1, $2, 'pending')`, id, price); err != nil {
		return "", "", 0, err
	}
	if _, err = tx.Exec(ctx,
		`INSERT INTO audit_log (client_id, actor, action) VALUES ($1, 'requester', 'request_created')`, id); err != nil {
		return "", "", 0, err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", "", 0, err
	}

	go s.notifyTeam(fmt.Sprintf("มีคำขอใช้บริการใหม่: %s (รหัส %s) ยอด %.0f บาท รอชำระเงิน\nดูที่ %s ส่วนกลาง > คำขอใช้บริการ", in.Name, code, float64(price)/100, s.cfg.PublicWebURL))
	return id, code, price, nil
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
	var slipPending bool
	var payStatus string
	err := s.db.QueryRow(c.Context(),
		`SELECT c.name, c.status, p.name, COALESCE(p.price_satang, 0), lc.basic_id,
		        EXISTS (SELECT 1 FROM payment_slips ps WHERE ps.client_id = c.id AND ps.status = 'submitted'),
		        COALESCE((SELECT pay.status FROM payments pay WHERE pay.client_id = c.id ORDER BY pay.created_at DESC LIMIT 1), '')
		   FROM clients c
		   LEFT JOIN packages p ON p.id = c.package_id
		   LEFT JOIN line_channels lc ON lc.client_id = c.id AND lc.kind = 'client'
		  WHERE c.request_code = $1`, code).Scan(&name, &status, &pkg, &amount, &basicID, &slipPending, &payStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"name":           name,
		"status":         status,
		"package":        pkg,
		"amount_satang":  amount,
		"basic_id":       basicID,
		"slip_pending":   slipPending,
		"payment_status": payStatus,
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

// requestPayment returns the PromptPay QR text for a request that is still waiting for payment.
// The web page turns the text into a QR image. Payment is confirmed by a person (see
// confirmPayment in platform.go) because a plain PromptPay QR gives us no payment callback.
func (s *Server) requestPayment(c *fiber.Ctx) error {
	code := strings.ToUpper(c.Params("code"))
	cfg := s.getPaymentSettings(c.Context())
	if len(code) != 6 || cfg.PromptPayID == "" {
		return fiber.NewError(fiber.StatusNotFound, "not available")
	}
	var status, payStatus string
	var amount int64
	err := s.db.QueryRow(c.Context(),
		`SELECT c.status, COALESCE(p.status, ''), COALESCE(p.amount_satang, 0)
		   FROM clients c
		   LEFT JOIN LATERAL (SELECT status, amount_satang FROM payments WHERE client_id = c.id ORDER BY created_at DESC LIMIT 1) p ON true
		  WHERE c.request_code = $1`, code).Scan(&status, &payStatus, &amount)
	// The QR is shown while a payment is still open: first time, or again after a slip was rejected.
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (payStatus != "pending" || (status != "awaiting_payment" && status != "creating_oa" && status != "ready"))) {
		return fiber.NewError(fiber.StatusNotFound, "not available")
	}
	if err != nil {
		return err
	}
	payload, err := promptpay.Payload(cfg.PromptPayID, amount)
	if err != nil {
		log.Printf("promptpay: %v", err)
		return fiber.NewError(fiber.StatusServiceUnavailable, "payment not available")
	}
	return c.JSON(fiber.Map{"amount_satang": amount, "payload": payload, "account_name": cfg.AccountName})
}

// requestQR draws the PromptPay QR as a PNG so LINE can show it as a picture in the chat.
// Same conditions as requestPayment: only while a payment is still open for this code.
func (s *Server) requestQR(c *fiber.Ctx) error {
	code := strings.ToUpper(strings.TrimSuffix(c.Params("code"), ".png"))
	payload, ok, err := s.paymentPayloadFor(c.Context(), code)
	if err != nil {
		return err
	}
	if !ok {
		return fiber.NewError(fiber.StatusNotFound, "not available")
	}
	png, err := qrcode.Encode(payload, qrcode.Medium, 512)
	if err != nil {
		return err
	}
	c.Set("Content-Type", "image/png")
	c.Set("Cache-Control", "private, max-age=300")
	return c.Send(png)
}

// paymentPayloadFor returns the PromptPay payload for a request that still has an open payment.
func (s *Server) paymentPayloadFor(ctx context.Context, code string) (string, bool, error) {
	cfg := s.getPaymentSettings(ctx)
	if len(code) != 6 || cfg.PromptPayID == "" {
		return "", false, nil
	}
	var status, payStatus string
	var amount int64
	err := s.db.QueryRow(ctx,
		`SELECT c.status, COALESCE(p.status, ''), COALESCE(p.amount_satang, 0)
		   FROM clients c
		   LEFT JOIN LATERAL (SELECT status, amount_satang FROM payments WHERE client_id = c.id ORDER BY created_at DESC LIMIT 1) p ON true
		  WHERE c.request_code = $1`, code).Scan(&status, &payStatus, &amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if payStatus != "pending" || (status != "awaiting_payment" && status != "creating_oa" && status != "ready") {
		return "", false, nil
	}
	payload, err := promptpay.Payload(cfg.PromptPayID, amount)
	if err != nil {
		log.Printf("promptpay: %v", err)
		return "", false, nil
	}
	return payload, true, nil
}

// storefrontInfo: GET /api/public/storefront — the storefront OA's add-friend ID, so the web page
// can tell customers where to send their request code. Public on purpose (it is the OA's public ID).
func (s *Server) storefrontInfo(c *fiber.Ctx) error {
	var basicID string
	err := s.db.QueryRow(c.Context(),
		`SELECT COALESCE(basic_id, '') FROM line_channels WHERE kind = 'storefront' AND active ORDER BY created_at LIMIT 1`).Scan(&basicID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return c.JSON(fiber.Map{"basic_id": basicID})
}
