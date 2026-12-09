package server

import (
	"context"
	"log"
)

const (
	msgSlipReceived     = "ได้รับสลิปแล้วค่ะ ทีมงานกำลังตรวจสอบยอดและตั้งค่า LINE OA เลขาให้ไปพร้อมกัน เสร็จแล้วจะแจ้งในแชตนี้ค่ะ"
	msgPaymentConfirmed = "ทีมงานตรวจสอบยอดเรียบร้อยแล้วค่ะ ขอบคุณค่ะ"
)

// proceedOnSlip is called when a customer sends a slip. The customer moves on to "creating_oa" at
// once (the team creates the LINE OA while it checks the slip), and the payment is marked
// "verifying" until a person confirms it. Safe to call twice.
func (s *Server) proceedOnSlip(ctx context.Context, clientID string, notify bool) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`UPDATE payments SET status = 'verifying' WHERE client_id = $1 AND status = 'pending'`, clientID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx,
		`UPDATE clients SET status = 'creating_oa', updated_at = now() WHERE id = $1 AND status = 'awaiting_payment'`, clientID)
	if err != nil {
		return err
	}
	moved := tag.RowsAffected() > 0
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_log (client_id, actor, action) VALUES ($1, 'requester', 'slip_submitted')`, clientID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if moved && notify { // notify=false when the customer sent the slip in chat and is answered there
		go s.notifyOwner(clientID, msgSlipReceived)
	}
	return nil
}

// markPaid is called when a payment is confirmed (by the team, or by the dev button). If the
// client is still waiting for payment it moves on to "creating_oa"; if it already moved on
// after a slip, only the payment changes. Safe to call twice.
//
// Until a payment gateway exists, POST /api/dev/requests/:code/pay (dev only) also simulates it.
func (s *Server) markPaid(ctx context.Context, clientID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var wasVerifying bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM payments WHERE client_id = $1 AND status = 'verifying')`, clientID).Scan(&wasVerifying); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE payments SET status = 'paid', paid_at = now() WHERE client_id = $1 AND status IN ('pending', 'verifying')`,
		clientID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx,
		`UPDATE clients SET status = 'creating_oa', updated_at = now() WHERE id = $1 AND status = 'awaiting_payment'`,
		clientID)
	if err != nil {
		return err
	}
	moved := tag.RowsAffected() > 0 // false when the client already moved on after a slip, or a retry
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_log (client_id, actor, action) VALUES ($1, 'payment', 'payment_confirmed')`,
		clientID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	switch {
	case moved:
		go s.notifyOwner(clientID, msgPaid)
	case wasVerifying:
		go s.notifyOwner(clientID, msgPaymentConfirmed)
	}
	// If the team already attached the OA while the slip was being checked, deliver it now.
	// A failure here must not undo the confirmation that is already saved; attaching the OA
	// again (or confirming again) retries it.
	if _, err := s.releaseIfReady(ctx, clientID); err != nil {
		log.Printf("release OA: %v", err)
	}
	return nil
}
