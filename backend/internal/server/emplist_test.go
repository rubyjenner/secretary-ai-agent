package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseEmpList(t *testing.T) {
	cases := []struct {
		text  string
		page  int
		ended bool
		ok    bool
	}{
		{"รายชื่อ", 1, false, true},
		{"รายชื่อทั้งหมด", 1, false, true},
		{"ขอรายชื่อพนักงานทั้งหมดหน่อยค่ะ", 1, false, true},
		{"พนักงานทั้งหมด", 1, false, true},
		{"รายชื่อ หน้า 2", 2, false, true},
		{"รายชื่อ หน้า 3 รวมลาออก", 3, true, true},
		{"รายชื่อรวมที่ลาออก", 1, true, true},
		{"LIST", 1, false, true},
		{"รายชื่อสมชาย", 0, false, false}, // a search for a person, not the list
		{"สมชาย", 0, false, false},
		{"รายชื่อ หน้า 0", 0, false, false},
	}
	for _, c := range cases {
		page, ended, ok := parseEmpList(c.text)
		if ok != c.ok || (ok && (page != c.page || ended != c.ended)) {
			t.Errorf("parseEmpList(%q) = %d,%v,%v want %d,%v,%v", c.text, page, ended, ok, c.page, c.ended, c.ok)
		}
	}
	for _, e := range []bool{false, true} {
		if p, en, ok := parseEmpList(listCmd(4, e)); !ok || p != 4 || en != e {
			t.Errorf("round trip of listCmd failed: %d %v %v", p, en, ok)
		}
	}
}

func TestBuildEmpList(t *testing.T) {
	today := d(2026, 12, 17)
	end := d(2026, 6, 1)
	start := d(2027, 1, 1)
	var emps []employee
	for i := 1; i <= 20; i++ {
		emps = append(emps, employee{EmpNo: fmt.Sprintf("E%02d", i), FirstTH: "ชื่อ", LastTH: fmt.Sprintf("N%02d", i), Position: "Dev"})
	}
	emps[0].EndDate = &end
	emps[1].StartDate = &start
	emps[2].Nickname = "นิด"

	p := buildEmpList(emps, 1, false, today)
	if p.Pages != 2 || p.Total != 19 || strings.Contains(p.Text, "E01") || !strings.Contains(p.Text, "E02") || !strings.Contains(p.Text, "[ยังไม่เริ่มงาน]") || !strings.Contains(p.Text, "(นิด)") {
		t.Errorf("page 1: pages=%d total=%d\n%s", p.Pages, p.Total, p.Text)
	}
	if got := strings.Count(p.Text, "\nE"); got != listPageSize {
		t.Errorf("rows on page 1 = %d", got)
	}
	if p2 := buildEmpList(emps, 9, false, today); p2.Page != 2 || !strings.Contains(p2.Text, "E20") {
		t.Errorf("page past the end should show the last page: %d", p2.Page)
	}
	all := buildEmpList(emps, 1, true, today)
	if all.Total != 20 || !strings.Contains(all.Text, "E01") || !strings.Contains(all.Text, "[ลาออก]") {
		t.Errorf("with ended: total=%d", all.Total)
	}
	if e := buildEmpList(nil, 1, false, today); e.Total != 0 || e.Text == "" {
		t.Error("empty list text")
	}
}
