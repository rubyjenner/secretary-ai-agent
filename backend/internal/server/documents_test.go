package server

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCheckDocURL(t *testing.T) {
	ok := []string{
		"https://drive.google.com/file/d/abc/view?usp=sharing",
		"http://example.com/a.pdf",
	}
	bad := []string{
		"", "javascript:alert(1)", "ftp://x.com/a", "https://", "//x.com",
		"https://a.com/a b", "data:text/html,hi", "file:///etc/passwd", "drive.google.com/x",
	}
	for _, u := range ok {
		if err := checkDocURL(u); err != nil {
			t.Errorf("should accept %q: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := checkDocURL(u); err == nil {
			t.Errorf("should reject %q", u)
		}
	}
	if checkDocURL("https://a.com/"+strings.Repeat("x", maxDocURLRunes)) == nil {
		t.Error("a link over the limit must be rejected")
	}
}

func TestFormatDocs(t *testing.T) {
	docs := []docItem{
		{Title: "ไม่มีหมวด", URL: "https://a.com/1"},
		{Title: "สไลด์ A", URL: "https://a.com/2", Category: "อบรม"},
		{Title: "สไลด์ B", URL: "https://a.com/3", Category: "อบรม"},
	}
	out := formatDocs(docs)
	if strings.Count(out, "[อบรม]") != 1 {
		t.Errorf("category header must appear once: %q", out)
	}
	var many []docItem
	for i := 0; i < 100; i++ {
		many = append(many, docItem{Title: fmt.Sprintf("เอกสาร %d", i), URL: "https://a.com/" + strings.Repeat("x", 90), Category: "c"})
	}
	o := formatDocs(many)
	if n := len([]rune(o)); n > maxReplyRunes+1 {
		t.Errorf("message too long for LINE: %d runes", n)
	}
	if strings.Count(o, "•") > maxBotDocLines {
		t.Errorf("more than %d lines listed", maxBotDocLines)
	}
}

// Integration test against a real Postgres with migrations 001-008 applied. Skipped unless
// TEST_DATABASE_URL is set (use a database that is not your real data), e.g.
//
//	TEST_DATABASE_URL=postgres://secretary:secretary@localhost:5432/secretary go test ./internal/server -run Documents
func TestDocumentsAndDeliveryGate(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := &Server{db: pool}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var clientA, clientB, central1, central2 string
	must(pool.QueryRow(ctx, `INSERT INTO clients (name, status) VALUES ('T-DOC-A','creating_oa') RETURNING id::text`).Scan(&clientA))
	must(pool.QueryRow(ctx, `INSERT INTO clients (name, status) VALUES ('T-DOC-B','ready') RETURNING id::text`).Scan(&clientB))
	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE FROM client_documents WHERE client_id IN ($1,$2)`,
			`DELETE FROM audit_log WHERE client_id IN ($1,$2)`,
			`DELETE FROM payments WHERE client_id IN ($1,$2)`,
			`DELETE FROM line_channels WHERE client_id IN ($1,$2)`,
			`DELETE FROM clients WHERE id IN ($1,$2)`,
		} {
			pool.Exec(ctx, q, clientA, clientB)
		}
		pool.Exec(ctx, `DELETE FROM central_documents WHERE title LIKE 'T-DOC-%'`)
	})

	// ---- document library ----
	must(pool.QueryRow(ctx, `INSERT INTO central_documents (title, url, category) VALUES ('T-DOC-central-1','https://a.com/1','อบรม') RETURNING id::text`).Scan(&central1))
	must(pool.QueryRow(ctx, `INSERT INTO central_documents (title, url) VALUES ('T-DOC-central-2','https://a.com/2') RETURNING id::text`).Scan(&central2))

	// Pull one in, add an own link; the other client sees neither.
	_, err = pool.Exec(ctx, `INSERT INTO client_documents (client_id, central_id) VALUES ($1,$2)`, clientA, central1)
	must(err)
	_, err = pool.Exec(ctx, `INSERT INTO client_documents (client_id, title, url) VALUES ($1,'T-DOC-own','https://own.example/x')`, clientA)
	must(err)
	if _, err := pool.Exec(ctx, `INSERT INTO client_documents (client_id, central_id) VALUES ($1,$2)`, clientA, central1); err == nil {
		t.Error("the same central document must not be pulled in twice")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO client_documents (client_id, title) VALUES ($1,'no url')`, clientA); err == nil {
		t.Error("an own document without a link must be rejected")
	}

	docsA, err := s.queryClientDocs(ctx, clientA)
	must(err)
	if len(docsA) != 2 {
		t.Fatalf("client A library = %d docs, want 2", len(docsA))
	}
	docsB, err := s.queryClientDocs(ctx, clientB)
	must(err)
	if len(docsB) != 0 {
		t.Fatalf("client B must not see client A's documents, got %d", len(docsB))
	}
	if got := strings.Join(s.documentsReply(ctx, clientB), ""); !strings.Contains(got, "ยังไม่มีเอกสาร") {
		t.Errorf("empty library message, got %q", got)
	}
	if got := strings.Join(s.documentsReply(ctx, clientA), ""); !strings.Contains(got, "T-DOC-own") || !strings.Contains(got, "https://a.com/1") {
		t.Errorf("bot reply is missing documents: %q", got)
	}

	// An edit of the central document shows up in the team library (live reference).
	_, err = pool.Exec(ctx, `UPDATE central_documents SET title = 'T-DOC-renamed' WHERE id = $1`, central1)
	must(err)
	if got := strings.Join(s.documentsReply(ctx, clientA), ""); !strings.Contains(got, "T-DOC-renamed") {
		t.Errorf("central edit not visible to the team: %q", got)
	}

	// Removing from the team library keeps the central document; deleting the central one
	// removes the references.
	_, err = pool.Exec(ctx, `DELETE FROM client_documents WHERE client_id = $1 AND central_id = $2`, clientA, central1)
	must(err)
	var n int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM central_documents WHERE id = $1`, central1).Scan(&n))
	if n != 1 {
		t.Error("removing from a team library must not delete the central document")
	}
	_, err = pool.Exec(ctx, `INSERT INTO client_documents (client_id, central_id) VALUES ($1,$2)`, clientA, central2)
	must(err)
	_, err = pool.Exec(ctx, `DELETE FROM central_documents WHERE id = $1`, central2)
	must(err)
	must(pool.QueryRow(ctx, `SELECT count(*) FROM client_documents WHERE central_id = $1`, central2).Scan(&n))
	if n != 0 {
		t.Error("deleting a central document must remove its references")
	}

	// ---- delivery gate ----
	// A client with a payment that is still being verified, and an OA attached.
	_, err = pool.Exec(ctx, `INSERT INTO payments (client_id, amount_satang, status) VALUES ($1, 99000, 'verifying')`, clientA)
	must(err)
	_, err = pool.Exec(ctx,
		`INSERT INTO line_channels (kind, client_id, channel_id, channel_secret_enc, access_token_enc, basic_id)
		 VALUES ('client', $1, 'T-DOC-CH-A', 'x', 'x', '@tdoc')`, clientA)
	must(err)

	released, err := s.releaseIfReady(ctx, clientA)
	must(err)
	if released {
		t.Fatal("must not deliver while the payment is only being verified")
	}
	var status string
	must(pool.QueryRow(ctx, `SELECT status FROM clients WHERE id = $1`, clientA).Scan(&status))
	if status != "creating_oa" {
		t.Fatalf("status = %q, want creating_oa", status)
	}

	// Slip rejected: back to pending, still not delivered.
	_, err = pool.Exec(ctx, `UPDATE payments SET status = 'pending' WHERE client_id = $1`, clientA)
	must(err)
	if released, err = s.releaseIfReady(ctx, clientA); err != nil || released {
		t.Fatalf("must not deliver with a pending payment (released=%v err=%v)", released, err)
	}

	// Confirmed: delivered once, and a second call does nothing.
	must(s.markPaid(ctx, clientA))
	must(pool.QueryRow(ctx, `SELECT status FROM clients WHERE id = $1`, clientA).Scan(&status))
	if status != "ready" {
		t.Fatalf("after confirming the payment status = %q, want ready", status)
	}
	if released, err = s.releaseIfReady(ctx, clientA); err != nil || released {
		t.Fatalf("a second release must do nothing (released=%v err=%v)", released, err)
	}
	must(pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE client_id = $1 AND action = 'oa_delivered'`, clientA).Scan(&n))
	if n != 1 {
		t.Errorf("oa_delivered audited %d times, want 1", n)
	}
}
