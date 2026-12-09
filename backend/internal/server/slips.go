package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"secretary-ai-agent/backend/internal/promptpay"
)

const (
	maxSlipBytes      = 3 * 1024 * 1024
	maxPendingSlips   = 3
	settingPromptPay  = "promptpay_id"
	settingAccountNam = "account_name"
	msgSlipRejected   = "ขออภัยค่ะ ทีมงานตรวจสลิปแล้วยังไม่ตรงกับยอดหรือบัญชี กรุณาตรวจสอบและส่งรูปสลิปใหม่ในแชตนี้ได้เลยค่ะ (หรือที่หน้าชำระเงินบนเว็บ)"
)

// ---------- payment settings (platform admin) ----------

type paymentSettings struct {
	PromptPayID string `json:"promptpay_id"`
	AccountName string `json:"account_name"`
}

// paymentSettings reads the receiving account. The database wins; PROMPTPAY_ID in .env is only
// the fallback so an existing setup keeps working.
func (s *Server) getPaymentSettings(ctx context.Context) paymentSettings {
	out := paymentSettings{PromptPayID: s.cfg.PromptPayID}
	rows, err := s.db.Query(ctx, `SELECT key, value FROM settings WHERE key IN ($1, $2)`, settingPromptPay, settingAccountNam)
	if err != nil {
		log.Printf("settings: %v", err)
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		switch k {
		case settingPromptPay:
			if v != "" {
				out.PromptPayID = v
			}
		case settingAccountNam:
			out.AccountName = v
		}
	}
	return out
}

func (s *Server) getPaymentSettingsHandler(c *fiber.Ctx) error {
	return c.JSON(s.getPaymentSettings(c.Context()))
}

func (s *Server) putPaymentSettings(c *fiber.Ctx) error {
	var in paymentSettings
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	in.PromptPayID = strings.TrimSpace(in.PromptPayID)
	in.AccountName = strings.TrimSpace(in.AccountName)
	if len(in.AccountName) > 100 {
		return fiber.NewError(fiber.StatusBadRequest, "account name is too long")
	}
	if in.PromptPayID != "" {
		if _, err := promptpay.Payload(in.PromptPayID, 100); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "PromptPay ID must be a mobile number (0812345678) or a 13-digit ID")
		}
	}
	for k, v := range map[string]string{settingPromptPay: in.PromptPayID, settingAccountNam: in.AccountName} {
		if _, err := s.db.Exec(c.Context(),
			`INSERT INTO settings (key, value) VALUES ($1, $2)
			 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, k, v); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(c.Context(),
		`INSERT INTO audit_log (actor, action, target) VALUES ('platform_admin', 'payment_settings_changed', 'settings')`); err != nil {
		log.Printf("audit log: %v", err)
	}
	return c.JSON(in)
}

// ---------- customer: send a slip ----------

// submitSlip stores a slip image for the team to check. Only while the request waits for payment.
func (s *Server) submitSlip(c *fiber.Ctx) error {
	code := strings.ToUpper(c.Params("code"))
	if len(code) != 6 {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	fh, err := c.FormFile("slip")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "slip file is required")
	}
	if fh.Size <= 0 || fh.Size > maxSlipBytes {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "slip must be an image up to 3 MB")
	}
	f, err := fh.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]byte, fh.Size)
	if _, err := io.ReadFull(f, buf); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cannot read file")
	}
	// Decide the type from the bytes, never from the file name or the header the client sent.
	ct := http.DetectContentType(buf)
	if ct != "image/jpeg" && ct != "image/png" {
		return fiber.NewError(fiber.StatusUnsupportedMediaType, "slip must be a JPEG or PNG image")
	}

	ctx := c.Context()
	var id, name string
	// A slip is accepted while the payment is not confirmed yet. That includes a customer who
	// already moved on after a first slip and has to send a new one because the first was rejected.
	err = s.db.QueryRow(ctx,
		`SELECT c.id::text, c.name FROM clients c
		  WHERE c.request_code = $1 AND c.status IN ('awaiting_payment', 'creating_oa', 'ready')
		    AND EXISTS (SELECT 1 FROM payments p WHERE p.client_id = c.id AND p.status IN ('pending', 'verifying'))`,
		code).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "this request is not waiting for payment")
	}
	if err != nil {
		return err
	}
	if err := s.storeSlip(ctx, id, name, code, buf, ct, true); err != nil {
		if errors.Is(err, errTooManySlips) {
			return fiber.NewError(fiber.StatusTooManyRequests, "too many slips are waiting to be checked")
		}
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"status": "submitted"})
}

var errTooManySlips = errors.New("too many slips waiting")

// storeSlip saves a slip image, moves the request on to the next step and alerts the team.
// Shared by the web upload and by pictures sent in the LINE chat. notifyOwner is false when the
// caller answers the customer itself (chat) so the customer does not get two messages.
func (s *Server) storeSlip(ctx context.Context, clientID, name, code string, buf []byte, ct string, notifyOwner bool) error {
	var pending int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM payment_slips WHERE client_id = $1 AND status = 'submitted'`, clientID).Scan(&pending); err != nil {
		return err
	}
	if pending >= maxPendingSlips {
		return errTooManySlips
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO payment_slips (client_id, image, content_type) VALUES ($1, $2, $3)`, clientID, buf, ct); err != nil {
		return err
	}
	if err := s.proceedOnSlip(ctx, clientID, notifyOwner); err != nil {
		log.Printf("proceed on slip: %v", err)
	}
	go s.notifyTeam(fmt.Sprintf("ลูกค้าส่งสลิปแล้ว: %s (รหัส %s)\nลูกค้าไปขั้นสร้าง LINE OA แล้ว ตรวจสลิปและยอดในแอปธนาคาร แล้วกดยืนยันที่ %s ส่วนกลาง > การชำระเงิน", name, code, s.cfg.PublicWebURL))
	return nil
}

// ---------- platform admin: look at and decide on slips ----------

// slipImage serves one slip image to a logged-in team member.
func (s *Server) slipImage(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var img []byte
	var ct string
	err := s.db.QueryRow(c.Context(), `SELECT image, content_type FROM payment_slips WHERE id = $1 AND image IS NOT NULL`, id).Scan(&img, &ct)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	if err != nil {
		return err
	}
	c.Set("Content-Type", ct)
	c.Set("Cache-Control", "no-store")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(img)
}

// rejectSlip: the slip does not match. The image is deleted and the customer is asked to send again.
func (s *Server) rejectSlip(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var clientID string
	err := s.db.QueryRow(c.Context(),
		`UPDATE payment_slips SET status = 'rejected', image = NULL, reviewed_at = now()
		  WHERE id = $1 AND status = 'submitted' RETURNING client_id::text`, id).Scan(&clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "slip not found or already reviewed")
	}
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(c.Context(),
		`INSERT INTO audit_log (client_id, actor, action, target) VALUES ($1, 'platform_admin', 'slip_rejected', $2)`, clientID, id); err != nil {
		log.Printf("audit log: %v", err)
	}
	// No other slip waiting: the payment needs a new slip again.
	if _, err := s.db.Exec(c.Context(),
		`UPDATE payments SET status = 'pending'
		  WHERE client_id = $1 AND status = 'verifying'
		    AND NOT EXISTS (SELECT 1 FROM payment_slips WHERE client_id = $1 AND status = 'submitted')`, clientID); err != nil {
		log.Printf("reopen payment: %v", err)
	}
	// Tell the team whether the customer can actually be reached on LINE.
	var linked bool
	if err := s.db.QueryRow(c.Context(),
		`SELECT COALESCE(owner_line_user_id, '') <> '' FROM clients WHERE id = $1`, clientID).Scan(&linked); err != nil {
		log.Printf("owner linked: %v", err)
	}
	go s.notifyOwner(clientID, msgSlipRejected)
	return c.JSON(fiber.Map{"status": "rejected", "notified": linked})
}

// clearSlips marks submitted slips of a client as accepted and deletes their images.
func (s *Server) clearSlips(ctx context.Context, clientID string) {
	if _, err := s.db.Exec(ctx,
		`UPDATE payment_slips SET status = 'accepted', image = NULL, reviewed_at = now()
		  WHERE client_id = $1 AND status = 'submitted'`, clientID); err != nil {
		log.Printf("clear slips: %v", err)
	}
}
