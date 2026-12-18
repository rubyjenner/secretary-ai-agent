package server

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestIsEmpMonthlySummaryCommand(t *testing.T) {
	for _, input := range []string{"สรุปรายเดือน", "สรุปเดือนนี้", "สรุปพนักงาน", "สรุป", "รายงาน", "รายงานรายเดือน"} {
		if !isEmpMonthlySummaryCommand(input) {
			t.Errorf("expected %q to be recognized", input)
		}
	}
	for _, input := range []string{"สรุปรายชื่อ", "รายชื่อ"} {
		if isEmpMonthlySummaryCommand(input) {
			t.Errorf("did not expect %q to be recognized", input)
		}
	}
}

func TestBuildEmpMonthlySummary(t *testing.T) {
	today := d(2026, 12, 17)
	startNov := d(2026, 11, 30)
	startDec := d(2026, 12, 1)
	startFuture := d(2027, 1, 1)
	endDec := d(2026, 12, 10)
	endNov := d(2026, 11, 30)
	endFuture := d(2027, 1, 2)
	emps := []employee{
		{EmpNo: "A", StartDate: &startNov},                      // active, not a December hire
		{EmpNo: "B", StartDate: &startDec},                      // active, December hire
		{EmpNo: "C", StartDate: &startNov, EndDate: &endDec},    // left in December
		{EmpNo: "D", StartDate: &startFuture},                   // future, not active
		{EmpNo: "E", StartDate: &startNov, EndDate: &endNov},    // left before December
		{EmpNo: "F", StartDate: &startNov, EndDate: &endFuture}, // active today
	}
	got := buildEmpMonthlySummary(emps, today)
	if got.Headcount != 4 || got.Joined != 1 || got.Left != 1 || !got.Month.Equal(d(2026, 12, 1)) {
		t.Fatalf("summary = %+v", got)
	}
	text := formatEmpMonthlySummary(emps, today)
	for _, want := range []string{"ธ.ค. 2569", "พนักงานทั้งหมด: 4 คน", "พนักงานเข้าใหม่: 1 คน", "พนักงานลาออก: 1 คน"} {
		if !strings.Contains(text, want) {
			t.Errorf("summary missing %q: %s", want, text)
		}
	}
}

func TestMonthlySummaryMonthBoundary(t *testing.T) {
	today := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	start := d(2026, 12, 31)
	end := d(2027, 1, 1)
	got := buildEmpMonthlySummary([]employee{{EmpNo: "A", StartDate: &start, EndDate: &end}}, today)
	if got.Headcount != 0 || got.Joined != 0 || got.Left != 1 {
		t.Fatalf("January boundary summary = %+v", got)
	}
}

func TestMonthlySummaryCountsEmployeesOverlappingMonth(t *testing.T) {
	monthEnd := d(2027, 1, 1) // exclusive
	beforeMonth := d(2026, 11, 30)
	endAtMonthStart := d(2026, 12, 1)
	startAtLastDay := d(2026, 12, 31)
	endAtNextMonth := d(2027, 1, 1)
	emps := []employee{
		{EmpNo: "A"},                                                     // no dates: assumed employed during the month
		{EmpNo: "B", StartDate: &beforeMonth},                            // employed throughout December
		{EmpNo: "C", StartDate: &startAtLastDay},                         // joined on Dec 31
		{EmpNo: "D", StartDate: &beforeMonth, EndDate: &endAtMonthStart}, // ended before Dec 1 starts
		{EmpNo: "E", StartDate: &beforeMonth, EndDate: &endAtNextMonth},  // employed through Dec 31
		{EmpNo: "F", StartDate: &monthEnd},                               // starts in January
	}
	got := buildEmpMonthlySummary(emps, d(2026, 12, 17))
	if got.Headcount != 4 {
		t.Fatalf("December overlapping headcount = %d, want 4", got.Headcount)
	}
}

func TestParseEmpMonthlySummaryMonth(t *testing.T) {
	today := d(2026, 12, 17)
	got, ok := parseEmpMonthlySummaryMonth("สรุปรายเดือน", today)
	if !ok || !got.Equal(d(2026, 12, 1)) {
		t.Fatalf("current month = %v, %v", got, ok)
	}
	got, ok = parseEmpMonthlySummaryMonth("สรุปรายเดือน 11/2569", today)
	if !ok || !got.Equal(d(2026, 11, 1)) {
		t.Fatalf("historical month = %v, %v", got, ok)
	}
	if _, ok := parseEmpMonthlySummaryMonth("สรุปรายเดือน 13/2569", today); ok {
		t.Fatal("invalid month accepted")
	}
}

func TestFormatHistoricalEmpMonthlySummary(t *testing.T) {
	startNov := d(2026, 11, 12)
	endNov := d(2026, 11, 20)
	emps := []employee{{EmpNo: "A", StartDate: &startNov, EndDate: &endNov}}
	got := formatEmpMonthlySummaryForMonth(emps, d(2026, 11, 1))
	for _, want := range []string{"ประจำเดือน พ.ย. 2569", "พนักงานทั้งหมด: 1 คน", "พนักงานเข้าใหม่: 1 คน", "พนักงานลาออก: 1 คน"} {
		if !strings.Contains(got, want) {
			t.Errorf("summary missing %q: %s", want, got)
		}
	}
}

func TestParseEmpSummaryCommandMonths(t *testing.T) {
	today := d(2026, 12, 17)
	cases := []struct {
		in   string
		want time.Time
	}{
		{"สรุปรายเดือน", d(2026, 12, 1)},
		{"สรุป", d(2026, 12, 1)},
		{"รายงาน", d(2026, 12, 1)},
		{"รายงานค่ะ", d(2026, 12, 1)},
		{"รายงานรายเดือน", d(2026, 12, 1)},
		{"รายงานเดือนนี้", d(2026, 12, 1)},
		{"รายงานรายเดือน 11/2569", d(2026, 11, 1)},
		{"รายงานพนักงาน พ.ย.", d(2026, 11, 1)},
		{"สรุปค่ะ", d(2026, 12, 1)},
		{"สรุปหน่อยค่ะ", d(2026, 12, 1)},
		{"สรุปให้หน่อย", d(2026, 12, 1)},
		{"สรุปรายเดือนค่ะ", d(2026, 12, 1)},
		{"สรุปเดือนนี้", d(2026, 12, 1)},
		{"สรุปรายเดือน 11/2569", d(2026, 11, 1)},
		{"สรุปรายเดือน 10/2569", d(2026, 10, 1)},
		{"สรุปรายเดือน 11/69", d(2026, 11, 1)},
		{"สรุปรายเดือน 11/2026", d(2026, 11, 1)},
		{"สรุปรายเดือน 11", d(2026, 11, 1)},
		{"สรุปรายเดือนพ.ย", d(2026, 11, 1)},
		{"สรุปรายเดือน พ.ย.", d(2026, 11, 1)},
		{"สรุปรายเดือน พ.ย. 2569", d(2026, 11, 1)},
		{"สรุปรายเดือน พฤศจิกายน", d(2026, 11, 1)},
		{"สรุปรายเดือน พฤษจิกายน", d(2026, 11, 1)},
		{"สรุปรายเดือน เดือนพฤศจิกายน 2568", d(2025, 11, 1)},
		{"สรุปรายเดือน ตุลาคม", d(2026, 10, 1)},
		{"สรุปรายเดือน ม.ค.", d(2026, 1, 1)},
		{"สรุปรายเดือน November", d(2026, 11, 1)},
		{"สรุปรายเดือน เดือนที่แล้ว", d(2026, 11, 1)},
		{"สรุปพนักงาน ธ.ค.", d(2026, 12, 1)},
	}
	for _, c := range cases {
		got, ok := parseEmpMonthlySummaryMonth(c.in, today)
		if !ok || !got.Equal(c.want) {
			t.Errorf("%q = %v, %v; want %v", c.in, got, ok, c.want)
		}
	}
	// recognised as a summary command but the month is not valid -> hint, not a name search
	for _, in := range []string{"สรุปรายเดือน 13/2569", "สรุปรายเดือน 1/2570", "สรุปรายเดือน มกราคม 2570", "สรุปรายเดือน ฟหกด", "สรุปรายเดือน 11/2569 ธ.ค."} {
		if _, matched, ok := parseEmpSummaryCommand(in, today); !matched || ok {
			t.Errorf("%q matched=%v ok=%v, want matched and not ok", in, matched, ok)
		}
	}
	for _, in := range []string{"สรุปรายชื่อ", "สมชาย"} {
		if _, matched, _ := parseEmpSummaryCommand(in, today); matched {
			t.Errorf("%q should not be a summary command", in)
		}
	}
	// asking for "พ.ย." in January means last November
	if got, ok := parseEmpMonthlySummaryMonth("สรุปรายเดือน พ.ย.", d(2027, 1, 5)); !ok || !got.Equal(d(2026, 11, 1)) {
		t.Errorf("november in january = %v %v", got, ok)
	}
}

func TestEmpSummaryCard(t *testing.T) {
	emps := []employee{
		{EmpNo: "EMP002", FirstTH: "สมหญิง", LastTH: "รักงาน", StartDate: ptr(d(2022, 10, 16))},
		{EmpNo: "EMP003", FirstTH: "สมหมาย", LastTH: "ตั้งใจ", StartDate: ptr(d(2026, 11, 2))},
		{EmpNo: "EMP004", FirstTH: "สมรัก", LastTH: "มีนา", StartDate: ptr(d(2021, 4, 5)), EndDate: ptr(d(2026, 11, 30))},
	}
	joined, left := empSummaryPeople(emps, d(2026, 11, 1))
	if len(joined) != 1 || joined[0].EmpNo != "EMP003" || len(left) != 1 || left[0].EmpNo != "EMP004" {
		t.Fatalf("joined=%v left=%v", joined, left)
	}
	text := fmt.Sprint(empSummaryCard(emps, d(2026, 11, 1), "https://docs.google.com/spreadsheets/d/X/edit"))
	for _, want := range []string{"ประจำเดือน พ.ย. 2569", "▲", "▼", "สมหมาย ตั้งใจ", "EMP003", "สมรัก มีนา", "EMP004", "3 คน", "ดูทั้งหมดในชีต"} {
		if !strings.Contains(text, want) {
			t.Errorf("card missing %q", want)
		}
	}
	if strings.Contains(fmt.Sprint(empSummaryCard(emps, d(2026, 11, 1), "")), "ดูทั้งหมดในชีต") {
		t.Error("no sheet url -> no button")
	}
	dec := fmt.Sprint(empSummaryCard(emps, d(2026, 12, 1), ""))
	if !strings.Contains(dec, "ไม่มี") {
		t.Error("empty sections should say ไม่มี")
	}
}

func ptr(t time.Time) *time.Time { return &t }
