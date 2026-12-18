package server

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func row(v ...any) []any { return v }

// serial of a date as Google Sheets counts it (days since 1899-12-30)
func serial(y int, m time.Month, day int) float64 {
	return float64(int(time.Date(y, m, day, 0, 0, 0, 0, time.UTC).Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24))
}

func TestParseSheetDate(t *testing.T) {
	cases := []struct {
		raw   any
		shown string
		want  string
	}{
		{serial(2024, 1, 15), "15/01/2567", "2024-01-15"},
		{"15/01/2567", "15/01/2567", "2024-01-15"},
		{"2024-01-15", "2024-01-15", "2024-01-15"},
		{"5-3-2025", "5-3-2025", "2025-03-05"},
		{"31/02/2025", "31/02/2025", ""},
		{"", "", ""},
		{"ไม่ระบุ", "ไม่ระบุ", ""},
	}
	for _, c := range cases {
		got := ""
		if d := parseSheetDate(c.raw, c.shown); d != nil {
			got = d.Format("2006-01-02")
		}
		if got != c.want {
			t.Errorf("parseSheetDate(%v,%q) = %q, want %q", c.raw, c.shown, got, c.want)
		}
	}
}

func TestParseEmpSheet(t *testing.T) {
	shown := [][]any{
		row("รหัสพนักงาน", "ชื่อ (ไทย)", "นามสกุล (ไทย)", "First name", "Last name", "ชื่อเล่น", "ตำแหน่ง", "วันเกิด", "วันเริ่มงาน", "วันสิ้นสุด", "อายุงาน", "เบอร์ภายใน", "#เงินเดือน", "ชื่อ", "อีเมลบริษัท"),
		row("V001", "สมชาย", "ใจดี", "Somchai", "Jaidee", "ชาย", "เจ้าหน้าที่", "12/03/2538", "15/01/2567", "", "1 ปี", "101", "99999", "x", "somchai@example.com"),
		row(),
		row("v002", "", "", "Anna", "Lee", "แอนนา", "Manager", "1995-05-20", "2020-02-01", "2025-03-15"),
		row("V001", "ซ้ำ", "", "", "", "", "", "", "", ""),
		row("", "ไม่มีเลข"),
	}
	raw := [][]any{
		shown[0],
		row("V001", "สมชาย", "ใจดี", "Somchai", "Jaidee", "ชาย", "เจ้าหน้าที่", serial(1995, 3, 12), serial(2024, 1, 15), "", "", float64(101), 99999.0, "x"),
	}
	d, err := parseEmpSheet(shown, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Emps) != 3 {
		t.Fatalf("employees = %d", len(d.Emps))
	}
	e := d.Emps[0]
	if e.EmpNo != "V001" || e.FirstEN != "Somchai" || e.BirthDate == nil || e.BirthDate.Format("2006-01-02") != "1995-03-12" || e.StartDate.Format("2006-01-02") != "2024-01-15" {
		t.Errorf("first employee wrong: %+v", e)
	}
	// extra columns: เบอร์ภายใน, ชื่อ (second, duplicate role -> warning, not extra), อีเมลบริษัท; not #เงินเดือน, not อายุงาน
	var labels []string
	for _, f := range d.Fields {
		labels = append(labels, f.Label)
	}
	if strings.Join(labels, ",") != "เบอร์ภายใน,อีเมลบริษัท" {
		t.Errorf("extra fields = %v", labels)
	}
	if got := e.Extra[d.Fields[0].Key]; got != "101" {
		t.Errorf("extra value = %q", got)
	}
	a := d.Emps[1]
	if a.EndDate == nil || a.EndDate.Format("2006-01-02") != "2025-03-15" || a.BirthDate.Format("2006-01-02") != "1995-05-20" {
		t.Errorf("second employee dates wrong: %+v", a)
	}
	if len(d.Warn) < 2 {
		t.Errorf("expected warnings for duplicate title / duplicate number / missing number, got %v", d.Warn)
	}
	rows := cardRows(e, d.Fields, time.Date(2025, 4, 21, 0, 0, 0, 0, time.UTC))
	found := false
	for _, r := range rows {
		if r.label == "เบอร์ภายใน" && r.value == "101" {
			found = true
		}
		if r.label == "#เงินเดือน" || r.label == "อายุงาน" && r.value == "1 ปี" {
			t.Errorf("private or ignored column leaked: %v", r)
		}
	}
	if !found {
		t.Error("extra column missing on card")
	}

	if _, err := parseEmpSheet([][]any{row("ชื่อ", "นามสกุล")}, nil); err == nil {
		t.Error("missing employee-number column should fail")
	}
	if _, err := parseEmpSheet([][]any{row("เลขพนักงาน", "ตำแหน่ง")}, nil); err == nil {
		t.Error("missing name column should fail")
	}
}

func TestSheetsClientEndToEnd(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))

	tokenCalls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		tokenCalls++
		_ = r.ParseForm()
		parts := strings.Split(r.PostForm.Get("assertion"), ".")
		if len(parts) != 3 || r.PostForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
			http.Error(w, "bad", 400)
			return
		}
		sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
		sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
			http.Error(w, "bad signature", 400)
			return
		}
		claims, _ := base64.RawURLEncoding.DecodeString(parts[1])
		if !strings.Contains(string(claims), "spreadsheets.readonly") || !strings.Contains(string(claims), "bot@example.iam") {
			http.Error(w, "bad claims", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 3600})
	})
	mux.HandleFunc("/v4/spreadsheets/SHEET1/values/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no", 401)
			return
		}
		if !strings.Contains(r.URL.RawQuery, "valueRenderOption=") {
			http.Error(w, "no render", 400)
			return
		}
		vals := [][]any{{"เลขพนักงาน", "ชื่อ", "วันเริ่มงาน"}, {"V001", "สมชาย", "15/01/2567"}}
		if strings.Contains(r.URL.RawQuery, "UNFORMATTED") {
			vals[1][2] = serial(2024, 1, 15)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"values": vals})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	raw, _ := json.Marshal(map[string]string{"client_email": "bot@example.iam", "private_key": pemKey, "token_uri": srv.URL + "/token"})
	c, err := newSheetsClientFromKey(string(raw), "SHEET1", "พนักงาน")
	if err != nil {
		t.Fatal(err)
	}
	c.baseURL = srv.URL
	st := newEmpStore(c)
	d, err := st.get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Emps) != 1 || d.Emps[0].StartDate == nil || d.Emps[0].StartDate.Format("2006-01-02") != "2024-01-15" {
		t.Fatalf("data = %+v", d.Emps)
	}
	if _, err := st.get(context.Background()); err != nil || tokenCalls != 1 {
		t.Errorf("second read should use the cache and the cached token (token calls %d, err %v)", tokenCalls, err)
	}

	// Google unreachable after a good reading: keep serving the last good data
	st.ttl = 0
	srv.Close()
	d2, err := st.get(context.Background())
	if err != nil || len(d2.Emps) != 1 {
		t.Errorf("stale fallback failed: %v", err)
	}
	if _, err := st.refresh(context.Background()); err == nil {
		t.Error("refresh must report the real failure")
	}
}

func TestSheetsErrorExplained(t *testing.T) {
	c := &sheetsClient{email: "bot@x.iam"}
	cases := []struct {
		status int
		body   string
		want   string
	}{
		{403, `{"error":{"status":"PERMISSION_DENIED","message":"The caller does not have permission"}}`, "ยังไม่ได้แชร์ให้ bot@x.iam"},
		{403, `{"error":{"status":"PERMISSION_DENIED","details":[{"reason":"SERVICE_DISABLED"}]}}`, "ยังไม่ได้เปิด Google Sheets API"},
		{400, `{"error":{"status":"FAILED_PRECONDITION","message":"This operation is not supported for this document"}}`, "ไม่ใช่ Google Sheet จริง"},
		{400, `{"error":{"message":"Unable to parse range: Foo!A:ZZ"}}`, "GOOGLE_SHEET_TAB"},
		{404, `{}`, "GOOGLE_SHEET_ID"},
	}
	for _, cs := range cases {
		if got := c.explain(cs.status, cs.body).Error(); !strings.Contains(got, cs.want) {
			t.Errorf("explain(%d) = %q, want it to contain %q", cs.status, got, cs.want)
		}
	}
}
