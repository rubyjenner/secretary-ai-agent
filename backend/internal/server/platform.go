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

	"secretary-ai-agent/backend/internal/secrets"
)

// Platform admin handlers (us / partner). TODO(auth): requirePlatform is dev-only for now.

type clientRow struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Owner     *string   `json:"owner"`
	Members   *int      `json:"members"`
	Package   *string   `json:"package"`
	Status    string    `json:"status"`
	BasicID   *string   `json:"basic_id"`
	CreatedAt time.Time `json:"created_at"`
	// PaymentStatus is the latest payment of the request (pending, verifying, paid...).
	PaymentStatus *string `json:"payment_status"`
	// HasOwner is false for a team made by staff: nobody can get the web login link yet.
	HasOwner bool `json:"has_owner"`
}

// whereClause must be a constant fragment written in this file (never user input).
func (s *Server) queryClients(ctx context.Context, whereClause string) ([]clientRow, error) {
	rows, err := s.db.Query(ctx,
		`SELECT c.id::text, c.name, c.owner_name, c.expected_members, p.name, c.status, lc.basic_id, c.created_at,
		        (SELECT pay.status FROM payments pay WHERE pay.client_id = c.id ORDER BY pay.created_at DESC LIMIT 1),
		        c.owner_line_user_id IS NOT NULL
		   FROM clients c
		   LEFT JOIN packages p ON p.id = c.package_id
		   LEFT JOIN line_channels lc ON lc.client_id = c.id AND lc.kind = 'client' `+
			whereClause+` ORDER BY c.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []clientRow{}
	for rows.Next() {
		var r clientRow
		if err := rows.Scan(&r.ID, &r.Name, &r.Owner, &r.Members, &r.Package, &r.Status, &r.BasicID, &r.CreatedAt, &r.PaymentStatus, &r.HasOwner); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// createOwnerCode gives staff a one-time code. The person who sends the code to the team's own
// secretary OA becomes the owner (see claimOwner). For a team that already has an owner this is the
// hand-over: staff check who the new owner is, so the old owner cannot be replaced by a stranger.
func (s *Server) createOwnerCode(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid client id")
	}
	code, err := newInviteCode()
	if err != nil {
		return err
	}
	tag, err := s.db.Exec(c.Context(),
		`UPDATE clients SET owner_claim_code = $2, owner_claim_expires = now() + interval '24 hours'
		  WHERE id = $1 AND status <> 'cancelled'`, id, code)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusConflict, "ไม่พบทีม หรือทีมนี้ยุติบริการแล้ว")
	}
	return c.JSON(fiber.Map{"code": code, "hours": 24})
}

// endClient closes a team that stopped using the service. The data stays (it can be deleted later
// by hand), but nobody can log in to the web or use the secretary any more. The LINE OA itself has
// to be removed by staff in LINE Official Account Manager (LINE has no API for that).
func (s *Server) endClient(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid client id")
	}
	tag, err := s.db.Exec(c.Context(),
		`UPDATE clients SET status = 'cancelled', ended_at = now(), owner_claim_code = NULL, owner_claim_expires = NULL, updated_at = now()
		  WHERE id = $1 AND status IN ('paid', 'creating_oa', 'ready')`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusConflict, "ไม่พบทีมที่ใช้งานอยู่")
	}
	s.auditPlatform(c.Context(), "client.end", id)
	return c.JSON(fiber.Map{"ok": true})
}

// reopenClient undoes endClient (a slip of the finger, or the customer came back). The team returns
// to "ready" if its secretary OA is still bound, otherwise to "paid" so staff can bind an OA again.
func (s *Server) reopenClient(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid client id")
	}
	tag, err := s.db.Exec(c.Context(),
		`UPDATE clients c SET ended_at = NULL, updated_at = now(),
		        status = CASE WHEN EXISTS (SELECT 1 FROM line_channels lc WHERE lc.client_id = c.id AND lc.kind = 'client')
		                      THEN 'ready' ELSE 'paid' END
		  WHERE c.id = $1 AND c.status = 'cancelled' AND c.ended_at IS NOT NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusConflict, "ไม่พบทีมที่ยุติบริการ")
	}
	s.auditPlatform(c.Context(), "client.reopen", id)
	return c.JSON(fiber.Map{"ok": true})
}

// listRequests: every request with its status, for the progress track.
func (s *Server) listRequests(c *fiber.Ctx) error {
	out, err := s.queryClients(c.Context(), "")
	if err != nil {
		return err
	}
	return c.JSON(out)
}

// listClients: clients that are live (their own LINE OA is attached).
func (s *Server) listClients(c *fiber.Ctx) error {
	where := "WHERE c.status = 'ready'"
	if c.Query("ended") == "1" {
		where = "WHERE c.status = 'cancelled' AND c.ended_at IS NOT NULL"
	}
	out, err := s.queryClients(c.Context(), where)
	if err != nil {
		return err
	}
	return c.JSON(out)
}

// attachChannel links a LINE OA that a person created for a paid client. This is the
// semi-automatic "create the OA" step: LINE has no public API we know of for creating an OA,
// so a person creates it (under the shared LINE Provider) and registers it here.
//
// Delivery gate: binding the OA can happen before the payment is confirmed (the slow part is
// done in parallel), but the client only becomes "ready" and gets the add-friend link once
// the payment is confirmed (see releaseIfReady). Until then the status stays "creating_oa".
// While it is held, attaching again replaces the OA (fixes a typo in the secret or token).
func (s *Server) attachChannel(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid client id")
	}
	var in struct {
		ChannelID     string `json:"channel_id"`
		ChannelSecret string `json:"channel_secret"`
		AccessToken   string `json:"access_token"`
		BasicID       string `json:"basic_id"`
	}
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	in.ChannelID = strings.TrimSpace(in.ChannelID)
	in.ChannelSecret = strings.TrimSpace(in.ChannelSecret)
	in.AccessToken = strings.TrimSpace(in.AccessToken)
	in.BasicID = strings.TrimSpace(in.BasicID)
	if in.ChannelID == "" || in.ChannelSecret == "" || in.AccessToken == "" || in.BasicID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "channel_id, channel_secret, access_token and basic_id are required")
	}
	if !strings.HasPrefix(in.BasicID, "@") {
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

	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM clients WHERE id = $1 FOR UPDATE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "client not found")
	}
	if err != nil {
		return err
	}
	if status != "creating_oa" {
		return fiber.NewError(fiber.StatusConflict, "client is not waiting for a LINE OA")
	}

	// Replace an OA that was attached earlier but not delivered yet.
	if _, err := tx.Exec(ctx, `DELETE FROM line_channels WHERE client_id = $1 AND kind = 'client'`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO line_channels (kind, client_id, channel_id, channel_secret_enc, access_token_enc, basic_id)
		 VALUES ('client', $1, $2, $3, $4, $5)`,
		id, in.ChannelID, secretEnc, tokenEnc, in.BasicID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fiber.NewError(fiber.StatusConflict, "channel already registered")
		}
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_log (client_id, actor, action, target) VALUES ($1, 'platform_admin', 'oa_attached', $2)`,
		id, in.ChannelID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	go s.autoSecretaryMenu(id)

	released, err := s.releaseIfReady(ctx, id)
	if err != nil {
		return err
	}
	if released {
		return c.JSON(fiber.Map{"status": "ready", "held": false})
	}
	// Bound, but the payment is not confirmed yet: nothing is sent to the customer.
	return c.JSON(fiber.Map{"status": "creating_oa", "held": true})
}

// releaseIfReady delivers the OA: it moves a client to "ready" and sends the add-friend link
// only when ALL of these hold, checked and applied in one statement so a retry or a race can
// not deliver twice:
//   - the client is "creating_oa" and has its own LINE OA attached
//   - a payment is confirmed (paid) and none is still pending or being verified
//
// It runs after attaching an OA and after a payment is confirmed, whichever happens last.
func (s *Server) releaseIfReady(ctx context.Context, clientID string) (bool, error) {
	var basicID *string
	err := s.db.QueryRow(ctx,
		`UPDATE clients c SET status = 'ready', updated_at = now()
		  WHERE c.id = $1 AND c.status = 'creating_oa'
		    AND EXISTS (SELECT 1 FROM line_channels lc WHERE lc.client_id = c.id AND lc.kind = 'client')
		    AND EXISTS (SELECT 1 FROM payments p WHERE p.client_id = c.id AND p.status = 'paid')
		    AND NOT EXISTS (SELECT 1 FROM payments p WHERE p.client_id = c.id AND p.status IN ('pending', 'verifying'))
		RETURNING (SELECT lc.basic_id FROM line_channels lc WHERE lc.client_id = c.id AND lc.kind = 'client' LIMIT 1)`,
		clientID).Scan(&basicID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO audit_log (client_id, actor, action) VALUES ($1, 'system', 'oa_delivered')`, clientID); err != nil {
		log.Printf("audit log: %v", err)
	}
	basic := ""
	if basicID != nil {
		basic = *basicID
	}
	go s.notifyOwner(clientID, fmt.Sprintf(msgReady, basic))
	return true, nil
}

type supportRow struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	Client    *string   `json:"client"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	// LastSender is who wrote last in the conversation ("user" = waiting for the team).
	LastSender *string `json:"last_sender"`
}

// listSupport: messages sent through the "ติดต่อทีมงาน" button, open ones first.
func (s *Server) listSupport(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT m.id::text, m.text, c.name, m.status, m.created_at,
		        (SELECT e.sender FROM support_events e WHERE e.support_id = m.id ORDER BY e.created_at DESC LIMIT 1)
		   FROM support_messages m LEFT JOIN clients c ON c.id = m.client_id
		  ORDER BY (m.status = 'open') DESC, m.created_at DESC LIMIT 100`)
	if err != nil {
		return err
	}
	defer rows.Close()

	out := []supportRow{}
	for rows.Next() {
		var r supportRow
		if err := rows.Scan(&r.ID, &r.Text, &r.Client, &r.Status, &r.CreatedAt, &r.LastSender); err != nil {
			return err
		}
		out = append(out, r)
	}
	return c.JSON(out)
}

// resolveSupport closes a message, optionally answering the user in LINE first.
// If the LINE message cannot be sent, the message stays open so nothing is lost.
func (s *Server) resolveSupport(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var in struct {
		Reply string `json:"reply"`
	}
	_ = c.BodyParser(&in) // the body is optional
	reply := strings.TrimSpace(in.Reply)
	if len([]rune(reply)) > 2000 {
		return fiber.NewError(fiber.StatusBadRequest, "reply is too long (max 2000 characters)")
	}

	ctx := c.Context()
	var lineUser, status string
	err := s.db.QueryRow(ctx, `SELECT line_user_id, status FROM support_messages WHERE id = $1`, id).Scan(&lineUser, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	if err != nil {
		return err
	}
	if status != "open" {
		return fiber.NewError(fiber.StatusConflict, "already closed")
	}

	if reply != "" {
		pctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := s.pushToUser(pctx, lineUser, reply); err != nil {
			log.Printf("support reply: %v", err)
			return fiber.NewError(fiber.StatusBadGateway, "ส่งข้อความไป LINE ไม่สำเร็จ (ผู้ใช้อาจบล็อก OA หรือโควตาข้อความเต็ม)")
		}
	}
	if reply != "" {
		if _, err := s.db.Exec(ctx,
			`INSERT INTO support_events (support_id, sender, text) VALUES ($1, 'team', $2)`, id, reply); err != nil {
			log.Printf("support event: %v", err)
		}
	}
	if _, err := s.db.Exec(ctx,
		`UPDATE support_messages SET status = 'closed', reply_text = NULLIF($2, ''), closed_at = now()
		  WHERE id = $1 AND status = 'open'`, id, reply); err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO audit_log (actor, action, target) VALUES ('platform_admin', 'support_closed', $1)`, id); err != nil {
		log.Printf("audit log: %v", err)
	}
	return c.JSON(fiber.Map{"status": "closed"})
}

type supportEvent struct {
	Sender    string    `json:"sender"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

// supportThread returns the whole conversation of one case, oldest first.
func (s *Server) supportThread(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	rows, err := s.db.Query(c.Context(),
		`SELECT sender, text, created_at FROM support_events WHERE support_id = $1 ORDER BY created_at`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []supportEvent{}
	for rows.Next() {
		var e supportEvent
		if err := rows.Scan(&e.Sender, &e.Text, &e.CreatedAt); err != nil {
			return err
		}
		out = append(out, e)
	}
	return c.JSON(out)
}

// replySupport answers in LINE and keeps the case open (close it with resolveSupport).
// The event is saved only after LINE accepted the message, so the thread never shows
// something the user did not receive.
func (s *Server) replySupport(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อความว่าง")
	}
	if len([]rune(text)) > 2000 {
		return fiber.NewError(fiber.StatusBadRequest, "reply is too long (max 2000 characters)")
	}

	ctx := c.Context()
	var lineUser, status string
	err := s.db.QueryRow(ctx, `SELECT line_user_id, status FROM support_messages WHERE id = $1`, id).Scan(&lineUser, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "not found")
	}
	if err != nil {
		return err
	}
	if status != "open" {
		return fiber.NewError(fiber.StatusConflict, "already closed")
	}

	pctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.pushToUser(pctx, lineUser, text); err != nil {
		log.Printf("support reply: %v", err)
		return fiber.NewError(fiber.StatusBadGateway, "ส่งข้อความไป LINE ไม่สำเร็จ (ผู้ใช้อาจบล็อก OA หรือโควตาข้อความเต็ม)")
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO support_events (support_id, sender, text) VALUES ($1, 'team', $2)`, id, text); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"status": "sent"})
}

type paymentRow struct {
	ClientID     string     `json:"client_id"`
	Client       string     `json:"client"`
	RequestCode  *string    `json:"request_code"`
	AmountSatang int64      `json:"amount_satang"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	PaidAt       *time.Time `json:"paid_at"`
	SlipID       *string    `json:"slip_id"`
	OwnerLinked  bool       `json:"owner_linked"` // false = the customer never linked a LINE account, so no LINE message can reach them
}

// listPayments: every payment, newest first, so a person can match incoming transfers.
func (s *Server) listPayments(c *fiber.Ctx) error {
	rows, err := s.db.Query(c.Context(),
		`SELECT c.id::text, c.name, c.request_code, p.amount_satang, p.status, p.created_at, p.paid_at,
		        (SELECT ps.id::text FROM payment_slips ps WHERE ps.client_id = c.id AND ps.status = 'submitted'
		          ORDER BY ps.created_at DESC LIMIT 1),
		        COALESCE(c.owner_line_user_id, '') <> ''
		   FROM payments p JOIN clients c ON c.id = p.client_id
		  ORDER BY p.created_at DESC LIMIT 200`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []paymentRow{}
	for rows.Next() {
		var r paymentRow
		if err := rows.Scan(&r.ClientID, &r.Client, &r.RequestCode, &r.AmountSatang, &r.Status, &r.CreatedAt, &r.PaidAt, &r.SlipID, &r.OwnerLinked); err != nil {
			return err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(out)
}

// confirmPayment: a person checked the bank account and confirms the transfer arrived.
// Safe to repeat: markPaid does nothing the second time.
func (s *Server) confirmPayment(c *fiber.Ctx) error {
	id := c.Params("clientId")
	if _, err := uuid.Parse(id); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var open bool
	err := s.db.QueryRow(c.Context(),
		`SELECT EXISTS (SELECT 1 FROM payments WHERE client_id = $1 AND status IN ('pending', 'verifying'))`, id).Scan(&open)
	if err != nil {
		return err
	}
	if !open {
		return fiber.NewError(fiber.StatusConflict, "no payment is waiting to be confirmed")
	}
	if err := s.markPaid(c.Context(), id); err != nil {
		return err
	}
	s.clearSlips(c.Context(), id)
	if _, err := s.db.Exec(c.Context(),
		`INSERT INTO audit_log (client_id, actor, action, target) VALUES ($1, 'platform_admin', 'payment_confirmed_manual', 'promptpay')`, id); err != nil {
		log.Printf("audit log: %v", err)
	}
	return c.JSON(fiber.Map{"status": "paid"})
}
