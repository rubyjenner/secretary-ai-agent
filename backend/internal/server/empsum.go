package server

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"secretary-ai-agent/backend/internal/linebot"
)

// summaryPrefixes are the command words, longest first.
var summaryPrefixes = []string{"สรุปรายเดือน", "รายงานรายเดือน", "สรุปเดือนนี้", "รายงานเดือนนี้", "สรุปพนักงาน", "รายงานพนักงาน", "สรุปเดือน", "รายงานเดือน"}

// monthAliases maps folded month names (foldName: no dots/spaces/tone marks) to 1..12.
var monthAliases = buildMonthAliases()

func buildMonthAliases() map[string]int {
	names := [][]string{
		{"มกราคม", "ม.ค.", "january", "jan"},
		{"กุมภาพันธ์", "ก.พ.", "february", "feb"},
		{"มีนาคม", "มี.ค.", "march", "mar"},
		{"เมษายน", "เม.ย.", "april", "apr"},
		{"พฤษภาคม", "พ.ค.", "may"},
		{"มิถุนายน", "มิ.ย.", "june", "jun"},
		{"กรกฎาคม", "กรกฏาคม", "ก.ค.", "july", "jul"},
		{"สิงหาคม", "ส.ค.", "august", "aug"},
		{"กันยายน", "ก.ย.", "september", "sep", "sept"},
		{"ตุลาคม", "ต.ค.", "october", "oct"},
		{"พฤศจิกายน", "พฤษจิกายน", "พ.ย.", "november", "nov"},
		{"ธันวาคม", "ธ.ค.", "december", "dec"},
	}
	m := map[string]int{}
	for i, list := range names {
		for _, n := range list {
			m[foldName(n)] = i + 1
		}
	}
	return m
}

var (
	reMonthYear = regexp.MustCompile(`^(\d{1,2})\s*[/\-.\s]\s*(\d{2,4})$`)
	reMonthOnly = regexp.MustCompile(`^(\d{1,2})$`)
	foldPrevKw  = []string{foldName("ที่แล้ว"), foldName("ที่ผ่านมา"), foldName("ก่อน"), foldName("ล่าสุด")}
	foldThisKw  = []string{foldName("นี้"), foldName("ปัจจุบัน")}
)

// parseEmpSummaryCommand reads "สรุปรายเดือน ..." commands.
// matched: the text starts with a summary command word.
// ok: the month part was understood and is not in the future.
// Accepted months: nothing / นี้ (this month), ที่แล้ว (last month), 11/2569, 11/69,
// 11 (this year), พ.ย., พ.ย. 2569, พฤศจิกายน, พฤศจิกายน 2569, Nov, November 2026.
func parseEmpSummaryCommand(command string, today time.Time) (month time.Time, matched, ok bool) {
	text := strings.ToLower(strings.TrimSpace(command))
	text = strings.Trim(text, "\"'“”‘’ ")
	rest, found := "", false
	// A bare "สรุป" (optionally with a polite ending) means the current month.
	bare := text
	for _, w := range []string{"ค่ะ", "คะ", "ครับ", "นะ", "หน่อย", "ด้วย", "ให้", " "} {
		bare = strings.ReplaceAll(bare, w, "")
	}
	if bare == "สรุป" || bare == "รายงาน" {
		today = dateOnly(today)
		return time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC), true, true
	}
	for _, p := range summaryPrefixes {
		if strings.HasPrefix(text, p) {
			rest, found = strings.TrimSpace(strings.TrimPrefix(text, p)), true
			break
		}
	}
	if !found {
		return time.Time{}, false, false
	}
	if text == "สรุปเดือนนี้" || text == "รายงานเดือนนี้" {
		rest = ""
	}
	today = dateOnly(today)
	cur := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, w := range []string{"ประจำเดือน", "ของเดือน", "เดือน", "ประจำ", "ของ"} {
		if strings.HasPrefix(rest, w) {
			rest = strings.TrimSpace(strings.TrimPrefix(rest, w))
			break
		}
	}
	rest = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), "ค่ะ"))
	rest = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(rest, "คะ"), "ครับ"))
	f := foldName(rest)
	if f == "" {
		return cur, true, true
	}
	for _, k := range foldThisKw {
		if f == k {
			return cur, true, true
		}
	}
	for _, k := range foldPrevKw {
		if f == k {
			return cur.AddDate(0, -1, 0), true, true
		}
	}
	var mo, yr int
	yearGiven := true
	if g := reMonthYear.FindStringSubmatch(rest); g != nil {
		mo, _ = strconv.Atoi(g[1])
		yr, _ = strconv.Atoi(g[2])
	} else if g := reMonthOnly.FindStringSubmatch(rest); g != nil {
		mo, _ = strconv.Atoi(g[1])
		yearGiven = false
	} else {
		// month name, optionally followed by a year
		best := ""
		for alias := range monthAliases {
			if strings.HasPrefix(f, alias) && len(alias) > len(best) {
				best = alias
			}
		}
		if best == "" {
			return time.Time{}, true, false
		}
		mo = monthAliases[best]
		tail := strings.TrimPrefix(f, best)
		if tail == "" {
			yearGiven = false
		} else {
			n, err := strconv.Atoi(strings.TrimPrefix(tail, "ปี"))
			if err != nil || len(strings.TrimPrefix(tail, "ปี")) < 2 || len(strings.TrimPrefix(tail, "ปี")) > 4 {
				return time.Time{}, true, false
			}
			yr = n
		}
	}
	if mo < 1 || mo > 12 {
		return time.Time{}, true, false
	}
	if !yearGiven {
		yr = today.Year()
		if time.Month(mo) > today.Month() {
			yr-- // "พ.ย." asked in January means last November
		}
	} else {
		if yr < 100 {
			yr += 2500 // two-digit Buddhist year, e.g. 69 -> 2569
		}
		if yr >= 2400 {
			yr -= 543
		}
	}
	if yr < 2000 {
		return time.Time{}, true, false
	}
	month = time.Date(yr, time.Month(mo), 1, 0, 0, 0, 0, time.UTC)
	if month.After(cur) {
		return time.Time{}, true, false
	}
	return month, true, true
}

// isEmpMonthlySummaryCommand: does the text look like a monthly-summary request
// (even if the month part is wrong)? The bot then answers with a hint instead of a name search.
func isEmpMonthlySummaryCommand(text string) bool {
	_, matched, _ := parseEmpSummaryCommand(text, todayBangkok())
	return matched
}

// parseEmpMonthlySummaryMonth returns the month when the command is valid.
func parseEmpMonthlySummaryMonth(command string, today time.Time) (time.Time, bool) {
	m, matched, ok := parseEmpSummaryCommand(command, today)
	return m, matched && ok
}

type empMonthlySummary struct {
	Headcount int
	Joined    int
	Left      int
	Month     time.Time
}

// buildEmpMonthlySummary counts distinct employees whose employment overlapped
// any day in the current calendar month, plus hires and exits dated within that month.
// EndDate is exclusive, matching empStatus: an employee is ended from EndDate onward.
func buildEmpMonthlySummary(emps []employee, today time.Time) empMonthlySummary {
	today = dateOnly(today)
	return buildEmpMonthlySummaryForMonth(emps, time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC))
}

func buildEmpMonthlySummaryForMonth(emps []employee, selectedMonth time.Time) empMonthlySummary {
	monthStart := time.Date(selectedMonth.Year(), selectedMonth.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, 0) // exclusive
	out := empMonthlySummary{Month: monthStart}
	for _, e := range emps {
		startedBeforeMonthEnd := e.StartDate == nil || dateOnly(*e.StartDate).Before(monthEnd)
		notEndedBeforeMonth := e.EndDate == nil || dateOnly(*e.EndDate).After(monthStart)
		if startedBeforeMonthEnd && notEndedBeforeMonth {
			out.Headcount++
		}
		if e.StartDate != nil {
			start := dateOnly(*e.StartDate)
			if !start.Before(monthStart) && start.Before(monthEnd) {
				out.Joined++
			}
		}
		if e.EndDate != nil {
			end := dateOnly(*e.EndDate)
			if !end.Before(monthStart) && end.Before(monthEnd) {
				out.Left++
			}
		}
	}
	return out
}

func formatEmpMonthlySummary(emps []employee, today time.Time) string {
	return formatEmpMonthlySummaryForMonth(emps, time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC))
}

func formatEmpMonthlySummaryForMonth(emps []employee, selectedMonth time.Time) string {
	s := buildEmpMonthlySummaryForMonth(emps, selectedMonth)
	monthName := thaiMonthsShort[int(s.Month.Month())-1]
	return fmt.Sprintf("สรุปข้อมูลพนักงาน ประจำเดือน %s %d\n\nพนักงานทั้งหมด: %d คน\nพนักงานเข้าใหม่: %d คน\nพนักงานลาออก: %d คน",
		monthName, s.Month.Year()+543, s.Headcount, s.Joined, s.Left)
}

func (s *Server) empMonthlySummaryForMonth(ctx context.Context, v empViewer, selectedMonth time.Time) []linebot.Message {
	if !s.emp.configured() {
		return textMessages("ยังไม่ได้เชื่อมต่อข้อมูลพนักงานค่ะ แจ้งแอดมินให้ตั้งค่า Google Sheet ก่อนนะคะ")
	}
	data, err := s.emp.get(ctx)
	if err != nil {
		log.Printf("empinfo monthly summary sheet: %v", err)
		return textMessages(msgEmpError)
	}
	who := strings.TrimSpace(v.name)
	if who == "" {
		who = "LINE"
	}
	s.auditSystem(ctx, "emp_monthly_summary", who)
	sheetURL := ""
	if s.emp.client != nil && strings.TrimSpace(s.emp.client.sheetID) != "" {
		sheetURL = "https://docs.google.com/spreadsheets/d/" + s.emp.client.sheetID + "/edit"
	}
	return []linebot.Message{empSummaryCard(data.Emps, selectedMonth, sheetURL)}
}

const msgEmpSummaryBad = "ไม่เข้าใจเดือนที่ต้องการค่ะ ลองพิมพ์แบบนี้ได้เลย\n• สรุป หรือ รายงาน\n• สรุปรายเดือน\n• สรุปรายเดือน พ.ย.\n• สรุปรายเดือน พฤศจิกายน\n• สรุปรายเดือน 11/2569\n• สรุปรายเดือน เดือนที่แล้ว\n(ดูย้อนหลังได้ ไม่รองรับเดือนในอนาคต)"
