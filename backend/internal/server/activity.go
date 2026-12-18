package server

import (
	"context"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// History of who did what and when (the audit_log table), for the platform team. Read only.
// Rows are written by the handlers through audit helpers; this file only reads them.

const (
	defaultActivityLimit = 50
	maxActivityLimit     = 200
)

// lookupText runs a query that returns one text value and returns "" when there is no row or on
// error. It is only for labelling the history, so a failure here must never block the real
// action.
func (s *Server) lookupText(ctx context.Context, query string, args ...any) string {
	var v string
	if err := s.db.QueryRow(ctx, query, args...).Scan(&v); err != nil {
		return ""
	}
	return v
}

type activityItem struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Who    string    `json:"who"`    // e-mail of the staff member for a login, else ""
	Action string    `json:"action"` // machine name, the web page turns it into words
	Target string    `json:"target"`
	Client string    `json:"client"` // team name, "" for platform-level actions
}

// listActivity returns the newest history first. Paging: pass the smallest id seen as `before`.
// Optional filters: client_id (one team), actor (platform_admin, client_admin, requester, system, payment).
func (s *Server) listActivity(c *fiber.Ctx) error {
	limit, err := strconv.Atoi(c.Query("limit", strconv.Itoa(defaultActivityLimit)))
	if err != nil || limit < 1 {
		limit = defaultActivityLimit
	}
	if limit > maxActivityLimit {
		limit = maxActivityLimit
	}
	before := int64(0)
	if v := c.Query("before"); v != "" {
		if before, err = strconv.ParseInt(v, 10, 64); err != nil || before < 0 {
			return fiber.NewError(fiber.StatusBadRequest, "invalid before")
		}
	}
	var clientFilter *string
	if v := c.Query("client_id"); v != "" {
		if _, err := uuid.Parse(v); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid client_id")
		}
		clientFilter = &v
	}
	var actorFilter *string
	if v := c.Query("actor"); v != "" {
		switch v {
		case "platform_admin", "client_admin", "requester", "system", "payment":
			actorFilter = &v
		default:
			return fiber.NewError(fiber.StatusBadRequest, "invalid actor")
		}
	}

	rows, err := s.db.Query(c.Context(),
		`SELECT l.id, l.at, l.actor, COALESCE(a.email, ''), l.action, COALESCE(l.target, ''), COALESCE(cl.name, '')
		   FROM audit_log l
		   LEFT JOIN clients cl ON cl.id = l.client_id
		   LEFT JOIN platform_admins a ON l.action = 'login' AND a.id::text = l.target
		  WHERE ($1::bigint = 0 OR l.id < $1)
		    AND ($2::uuid IS NULL OR l.client_id = $2)
		    AND ($3::text IS NULL OR l.actor = $3)
		  ORDER BY l.id DESC LIMIT $4`, before, clientFilter, actorFilter, limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []activityItem{}
	for rows.Next() {
		var it activityItem
		if err := rows.Scan(&it.ID, &it.At, &it.Actor, &it.Who, &it.Action, &it.Target, &it.Client); err != nil {
			return err
		}
		if it.Action == "login" {
			it.Target = "" // the id of the admin is not useful to read; Who has the e-mail
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(out)
}
