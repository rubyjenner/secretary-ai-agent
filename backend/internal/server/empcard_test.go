package server

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func d(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }

func TestTenureText(t *testing.T) {
	cases := []struct {
		from, to time.Time
		want     string
	}{
		{d(2024, 1, 15), d(2025, 4, 21), "1 ปี 3 เดือน 6 วัน"},
		{d(2025, 1, 1), d(2025, 7, 1), "6 เดือน"},
		{d(2025, 1, 31), d(2025, 3, 1), "1 เดือน 1 วัน"},
		{d(2024, 2, 29), d(2025, 2, 28), "1 ปี"},
		{d(2025, 5, 5), d(2025, 5, 5), "0 วัน"},
		{d(2025, 5, 5), d(2025, 5, 12), "7 วัน"},
		{d(2020, 3, 10), d(2025, 3, 10), "5 ปี"},
		{d(2025, 6, 1), d(2025, 5, 1), "ยังไม่เริ่มงาน"},
	}
	for _, c := range cases {
		if got := tenureText(c.from, c.to); got != c.want {
			t.Errorf("tenureText(%v,%v) = %q, want %q", c.from, c.to, got, c.want)
		}
	}
}

func TestAgeAndDate(t *testing.T) {
	if got := ageYears(d(1990, 6, 15), d(2025, 6, 14)); got != 34 {
		t.Errorf("age before birthday = %d", got)
	}
	if got := ageYears(d(1990, 6, 15), d(2025, 6, 15)); got != 35 {
		t.Errorf("age on birthday = %d", got)
	}
	if got := thaiDate(d(2025, 3, 5)); got != "5 มี.ค. 2568" {
		t.Errorf("thaiDate = %q", got)
	}
}

func TestCardRowsAndStatus(t *testing.T) {
	start, birth, end := d(2024, 1, 15), d(1995, 3, 12), d(2025, 3, 15)
	e := employee{EmpNo: "V001", FirstTH: "สมชาย", LastTH: "ใจดี", Nickname: "ชาย", Position: "เจ้าหน้าที่", BirthDate: &birth, StartDate: &start,
		Extra: map[string]string{"f1": "081-234-5678", "f2": "2025-06-01", "f3": "secret"}}
	fields := []empField{
		{Key: "f2", Label: "วันบรรจุ", Kind: "date", Sort: 2, ShowOnCard: true},
		{Key: "f1", Label: "เบอร์ภายใน", Kind: "text", Sort: 1, ShowOnCard: true},
		{Key: "f3", Label: "ลับ", Kind: "text", Sort: 3, ShowOnCard: false},
	}
	today := d(2025, 4, 21)
	var labels []string
	vals := map[string]string{}
	for _, r := range cardRows(e, fields, today) {
		labels = append(labels, r.label)
		vals[r.label] = r.value
	}
	want := "เลขพนักงาน,ชื่อเล่น,ตำแหน่ง,วันเกิด,วันเริ่มงาน,อายุงาน,เบอร์ภายใน,วันบรรจุ"
	if strings.Join(labels, ",") != want {
		t.Errorf("rows = %v", labels)
	}
	if vals["อายุงาน"] != "1 ปี 3 เดือน 6 วัน" || vals["วันบรรจุ"] != "1 มิ.ย. 2568" || !strings.Contains(vals["วันเกิด"], "อายุ 30 ปี") {
		t.Errorf("values = %v", vals)
	}
	if empStatus(e, today) != "active" {
		t.Error("expected active")
	}
	e.EndDate = &end
	if empStatus(e, today) != "ended" || empTenure(e, today) != "1 ปี 2 เดือน" {
		t.Errorf("ended: %s %s", empStatus(e, today), empTenure(e, today))
	}
	card := empCard(e, fields, today)
	if card["type"] != "flex" {
		t.Error("not a flex message")
	}
}

func TestSearchWords(t *testing.T) {
	cases := map[string][]string{
		"ขอข้อมูลสมชายหน่อยค่ะ": {"สมชาย", "ขอข้อมูลสมชายหน่อยค่ะ"},
		"ขอข้อมูล สมชาย ใจดี":   {"สมชาย ใจดี", "ขอข้อมูล สมชาย ใจดี"},
		"V001":  {"v001"},
		"หาญ":   {"ญ", "หาญ"}, // caller tries exact matches of every word first
		"พี่เอ": {"เอ", "พี่เอ"},
	}
	for in, want := range cases {
		got := empSearchWords(in)
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("empSearchWords(%q) = %v, want %v", in, got, want)
		}
	}
	if empIntent("เมนู") != "menu" || empIntent("สวัสดี") != "greet" || empIntent("สมชาย") != "search" {
		t.Error("intent")
	}
}

func TestCardStatusFromSheet(t *testing.T) {
	today := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	fields := []empField{{Key: "16", Label: "สถานะ", Kind: "text", ShowOnCard: true}, {Key: "13", Label: "เบอร์ติดต่อ", Kind: "text", ShowOnCard: true}}
	e := employee{EmpNo: "EMP003", FirstTH: "สมหมาย", Extra: map[string]string{"16": "Inactive", "13": "083-234-5678"}}
	for _, r := range cardRows(e, fields, today) {
		if r.label == "สถานะ" {
			t.Errorf("status should be at the top, not in the rows")
		}
	}
	card := empCard(e, fields, today)
	if !strings.Contains(fmt.Sprint(card), "สถานะ: Inactive") {
		t.Errorf("card head should show the sheet status: %v", card)
	}
	// no status column -> automatic label still works and the row list is unchanged
	e2 := employee{EmpNo: "EMP004", FirstTH: "สมรัก", Extra: map[string]string{}}
	if !strings.Contains(fmt.Sprint(empCard(e2, nil, today)), "พนักงานปัจจุบัน") {
		t.Error("fallback label missing")
	}
}
