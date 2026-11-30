package server

import "context"

// markPaid is called when a payment is confirmed. After payment the client moves
// on automatically (no approval step) to "creating_oa". Safe to call twice
// (payment gateways retry callbacks).
//
// TODO(payment): call this from the real payment gateway webhook once chosen.
// Until then, POST /api/dev/requests/:code/pay (dev only) simulates it.
func (s *Server) markPaid(ctx context.Context, clientID string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`UPDATE payments SET status = 'paid', paid_at = now() WHERE client_id = $1 AND status = 'pending'`,
		clientID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx,
		`UPDATE clients SET status = 'creating_oa', updated_at = now() WHERE id = $1 AND status = 'awaiting_payment'`,
		clientID)
	if err != nil {
		return err
	}
	moved := tag.RowsAffected() > 0 // false when a gateway retries a callback we already handled
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_log (client_id, actor, action) VALUES ($1, 'payment', 'payment_confirmed')`,
		clientID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if moved {
		go s.notifyOwner(clientID, msgPaid)
	}
	return nil
}
