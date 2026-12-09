package server

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestInviteCodeFormat(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2000; i++ {
		c, err := newInviteCode()
		if err != nil {
			t.Fatal(err)
		}
		if !inviteRe.MatchString(c) {
			t.Fatalf("code %q does not match the format the bot accepts", c)
		}
		seen[c] = true
	}
	if len(seen) < 1990 {
		t.Fatalf("codes repeat too often: %d unique of 2000", len(seen))
	}
}

func TestClipKeepsShortAndTrimsLong(t *testing.T) {
	if clip("สั้น") != "สั้น" {
		t.Fatal("short text must be unchanged")
	}
	long := strings.Repeat("ก", maxReplyRunes+50)
	if got := []rune(clip(long)); len(got) != maxReplyRunes+1 {
		t.Fatalf("clipped to %d runes", len(got))
	}
}

// Integration test against a real Postgres with migrations 001-009 applied.
// Skipped unless TEST_DATABASE_URL is set, e.g.
//
//	TEST_DATABASE_URL=postgres://secretary:secretary@localhost:5432/secretary go test ./internal/server -run Secretary
func TestSecretaryAgainstDatabase(t *testing.T) {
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

	var clientA, clientB, teamX, teamY string
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(pool.QueryRow(ctx, `INSERT INTO clients (name, status, owner_line_user_id) VALUES ('T-A','ready','U_OWNER_A') RETURNING id::text`).Scan(&clientA))
	must(pool.QueryRow(ctx, `INSERT INTO clients (name, status, owner_line_user_id) VALUES ('T-B','ready','U_OWNER_B') RETURNING id::text`).Scan(&clientB))
	must(pool.QueryRow(ctx, `INSERT INTO teams (client_id, name) VALUES ($1,'X') RETURNING id::text`, clientA).Scan(&teamX))
	must(pool.QueryRow(ctx, `INSERT INTO teams (client_id, name) VALUES ($1,'Y') RETURNING id::text`, clientA).Scan(&teamY))
	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE FROM appointment_rsvps WHERE client_id IN ($1,$2)`,
			`DELETE FROM appointment_events WHERE client_id IN ($1,$2)`,
			`DELETE FROM applications WHERE client_id IN ($1,$2)`,
			`DELETE FROM sales_campaigns WHERE client_id IN ($1,$2)`,
			`DELETE FROM training_items WHERE client_id IN ($1,$2)`,
			`DELETE FROM invites WHERE client_id IN ($1,$2)`,
			`DELETE FROM qa_unanswered WHERE client_id IN ($1,$2)`,
			`DELETE FROM qa_items WHERE client_id IN ($1,$2)`,
			`DELETE FROM members WHERE client_id IN ($1,$2)`,
			`DELETE FROM teams WHERE client_id IN ($1,$2)`,
			`DELETE FROM clients WHERE id IN ($1,$2)`,
		} {
			pool.Exec(ctx, q, clientA, clientB)
		}
	})

	addQA := func(client, q, a string, kw []string, teams []string) {
		t.Helper()
		if teams == nil {
			_, err := pool.Exec(ctx, `INSERT INTO qa_items (client_id, question, answer, keywords) VALUES ($1,$2,$3,$4)`, client, q, a, kw)
			must(err)
			return
		}
		_, err := pool.Exec(ctx, `INSERT INTO qa_items (client_id, question, answer, keywords, team_ids) VALUES ($1,$2,$3,$4,$5::uuid[])`, client, q, a, kw, teams)
		must(err)
	}
	addQA(clientA, "ลางานต้องแจ้งล่วงหน้ากี่วัน", "A: แจ้ง 3 วัน", []string{"ลา"}, nil)
	addQA(clientA, "โบนัสทีม X ออกเมื่อไหร่", "A: โบนัส X ธันวาคม", []string{"โบนัส"}, []string{teamX})
	addQA(clientB, "ราคาสินค้าใหม่เท่าไหร่", "B: ข้อมูลลับของลูกค้า B", []string{"ราคา"}, nil)

	reply := func(client, user, text string) string {
		t.Helper()
		return strings.Join(s.secretaryReply(ctx, client, user, text), "\n")
	}
	expect := func(got, want, why string) {
		t.Helper()
		if !strings.Contains(got, want) {
			t.Errorf("%s: got %q, want it to contain %q", why, got, want)
		}
	}

	// Owner is recognised and answered; a stranger is not.
	expect(reply(clientA, "U_OWNER_A", "ลางานต้องแจ้งล่วงหน้ากี่วันคะ"), "A: แจ้ง 3 วัน", "owner gets the answer")
	expect(reply(clientA, "U_STRANGER", "ลางานต้องแจ้งล่วงหน้ากี่วัน"), "ยังไม่ได้เป็นสมาชิก", "stranger is refused")

	// Menus and application tracking.
	_, err = pool.Exec(ctx, `INSERT INTO sales_campaigns(client_id,title,description) VALUES($1,'T-CAMPAIGN','campaign test')`, clientA)
	must(err)
	_, err = pool.Exec(ctx, `INSERT INTO training_items(client_id,title,description) VALUES($1,'T-TRAINING','training test')`, clientA)
	must(err)
	expect(reply(clientA, "U_OWNER_A", "Sales Campaign"), "T-CAMPAIGN", "campaign menu")
	expect(reply(clientA, "U_OWNER_A", "Training"), "T-TRAINING", "training menu")
	expect(reply(clientA, "U_OWNER_A", "q&a"), "พิมพ์คำถาม", "Q&A menu")
	expect(reply(clientA, "U_OWNER_A", "สมัครเข้าโครงการ FA Prime"), "รับคำขอ", "application submitted")
	expect(reply(clientA, "U_OWNER_A", "Application"), "รับเรื่อง", "application tracking")
	_, err = pool.Exec(ctx, `INSERT INTO appointment_events(client_id,event_code,kind,title,starts_at,ends_at,capacity) VALUES($1,'TSTAPPT1','leader_slot','T-APPOINTMENT',now()+interval '1 hour',now()+interval '2 hours',1)`, clientA)
	must(err)
	expect(reply(clientA, "U_OWNER_A", "Appointment"), "TSTAPPT1", "appointment menu")
	expect(reply(clientA, "U_OWNER_A", "จอง TSTAPPT1"), "ลงทะเบียน", "appointment booking")
	expect(reply(clientA, "U_OWNER_A", "Appointment"), "ลงทะเบียนแล้ว", "appointment tracking")

	// Only the owner creates invites.
	invite := reply(clientA, "U_OWNER_A", "เชิญสมาชิก")
	expect(invite, "รหัสเชิญ:", "owner creates an invite")
	code := strings.TrimSpace(strings.SplitN(strings.SplitN(invite, "รหัสเชิญ:", 2)[1], "\n", 2)[0])
	if !inviteRe.MatchString(code) {
		t.Fatalf("could not read code from %q", invite)
	}

	// A code made for client A does not work on client B (tenant isolation).
	expect(reply(clientB, "U_MEMBER1", code), "รหัสเชิญไม่ถูกต้อง", "code is scoped to its own client")

	// Joining: lower-case is accepted, then the code is spent.
	expect(reply(clientA, "U_MEMBER1", strings.ToLower(code)), "ยินดีต้อนรับ", "member joins")
	expect(reply(clientA, "U_MEMBER2", code), "รหัสเชิญไม่ถูกต้อง", "a code works once")
	expect(reply(clientA, "U_MEMBER1", "ลางานต้องแจ้งล่วงหน้ากี่วัน"), "A: แจ้ง 3 วัน", "new member can ask")
	expect(reply(clientA, "U_MEMBER1", "เชิญสมาชิก"), "ผู้ดูแล", "member cannot invite")

	// A member never sees another client's Q&A.
	expect(reply(clientA, "U_MEMBER1", "ราคาสินค้าใหม่เท่าไหร่"), "ยังไม่มีคำตอบ", "no cross-client answers")
	if got := reply(clientA, "U_MEMBER1", "ราคาสินค้าใหม่เท่าไหร่"); strings.Contains(got, "ข้อมูลลับ") {
		t.Fatalf("leaked another client's answer: %q", got)
	}

	// Unanswered questions are stored once per open text.
	var n int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM qa_unanswered WHERE client_id = $1 AND text = 'ราคาสินค้าใหม่เท่าไหร่'`, clientA).Scan(&n))
	if n != 1 {
		t.Errorf("unanswered rows = %d, want 1 (asked twice)", n)
	}

	// Team scoping: member without team does not see team X's answer, a team X member does, the owner does.
	expect(reply(clientA, "U_MEMBER1", "โบนัสออกเมื่อไหร่"), "ยังไม่มีคำตอบ", "no-team member cannot see team Q&A")
	_, err = pool.Exec(ctx, `INSERT INTO members (client_id, team_id, line_user_id, status) VALUES ($1,$2,'U_TEAM_X','active'), ($1,$3,'U_TEAM_Y','active')`, clientA, teamX, teamY)
	must(err)
	expect(reply(clientA, "U_TEAM_X", "โบนัสทีม X ออกเมื่อไหร่"), "A: โบนัส X", "team X member sees team Q&A")
	expect(reply(clientA, "U_TEAM_Y", "โบนัสทีม X ออกเมื่อไหร่"), "ยังไม่มีคำตอบ", "team Y member does not")
	expect(reply(clientA, "U_OWNER_A", "โบนัสทีม X ออกเมื่อไหร่"), "A: โบนัส X", "owner sees every team")

	// A disabled member cannot get back in, with or without a new code.
	_, err = pool.Exec(ctx, `UPDATE members SET status = 'disabled' WHERE client_id = $1 AND line_user_id = 'U_MEMBER1'`, clientA)
	must(err)
	expect(reply(clientA, "U_MEMBER1", "ลางานต้องแจ้งล่วงหน้ากี่วัน"), "ยังใช้งานไม่ได้", "disabled member is blocked")
	code2 := strings.TrimSpace(strings.SplitN(strings.SplitN(reply(clientA, "U_OWNER_A", "เชิญสมาชิก"), "รหัสเชิญ:", 2)[1], "\n", 2)[0])
	expect(reply(clientA, "U_MEMBER1", code2), "ยังใช้งานไม่ได้", "disabled member cannot re-enable with a code")
	must(pool.QueryRow(ctx, `SELECT count(*) FROM invites WHERE client_id = $1 AND code = $2 AND used_by IS NULL`, clientA, code2).Scan(&n))
	if n != 1 {
		t.Errorf("the code must stay unused, rows = %d", n)
	}

	// Expired codes are rejected.
	_, err = pool.Exec(ctx, `UPDATE invites SET expires_at = now() - interval '1 minute' WHERE client_id = $1 AND code = $2`, clientA, code2)
	must(err)
	expect(reply(clientA, "U_LATE", code2), "รหัสเชิญไม่ถูกต้อง", "expired code")

	// The cap on open invites.
	for i := 0; i < maxOpenInvites+2; i++ {
		reply(clientA, "U_OWNER_A", "เชิญสมาชิก")
	}
	must(pool.QueryRow(ctx, `SELECT count(*) FROM invites WHERE client_id = $1 AND used_by IS NULL AND expires_at > now()`, clientA).Scan(&n))
	if n != maxOpenInvites {
		t.Errorf("open invites = %d, want cap %d", n, maxOpenInvites)
	}
}
