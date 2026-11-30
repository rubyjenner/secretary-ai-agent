package server

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// How long a case stays open after the TEAM replied and the user went quiet.
// A case where the user wrote last stays open: it is waiting for the team, so
// it must never disappear just because the team is slow.
const supportIdleClose = 15 * time.Minute

// CloseIdleSupport closes cases whose last message is from the team and is older
// than supportIdleClose. The user is not notified (a push would use LINE quota).
func CloseIdleSupport(ctx context.Context, pool *pgxpool.Pool) {
	rows, err := pool.Query(ctx,
		`UPDATE support_messages m SET status = 'closed', closed_at = now()
		  WHERE m.status = 'open'
		    AND (SELECT e.sender FROM support_events e WHERE e.support_id = m.id ORDER BY e.created_at DESC LIMIT 1) = 'team'
		    AND (SELECT max(e.created_at) FROM support_events e WHERE e.support_id = m.id) < now() - make_interval(secs => $1)
		  RETURNING m.id::text`, supportIdleClose.Seconds())
	if err != nil {
		log.Printf("close idle support: %v", err)
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if _, err := pool.Exec(ctx,
			`INSERT INTO audit_log (actor, action, target) VALUES ('system', 'support_auto_closed', $1)`, id); err != nil {
			log.Printf("audit log: %v", err)
		}
	}
	if len(ids) > 0 {
		log.Printf("auto-closed %d idle support case(s)", len(ids))
	}
}

// StartSupportJanitor runs CloseIdleSupport every minute until ctx is cancelled.
func StartSupportJanitor(ctx context.Context, pool *pgxpool.Pool) {
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				CloseIdleSupport(ctx, pool)
			}
		}
	}()
}
