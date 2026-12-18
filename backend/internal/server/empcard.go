package server

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"secretary-ai-agent/backend/internal/linebot"
)

// Employee info OA ("ข้อมูลพนักงาน แวนเนส พลัส"): pure helpers for the card, the tenure text and
// the way a typed request is turned into a search word. No database in this file, so it is easy to test.

type employee struct {
	ID        string
	EmpNo     string
	FirstTH   string
	LastTH    string
	FirstEN   string
	LastEN    string
	Nickname  string
	Position  string
	BirthDate *time.Time
	StartDate *time.Time
	EndDate   *time.Time
	Extra     map[string]string
}

type empField struct {
	ID         string
	Key        string
	Label      string
	Kind       string // text | date
	Sort       int
	ShowOnCard bool
}

// bangkok is fixed at UTC+7 so it works even where the time zone database is missing.
var bangkok = time.FixedZone("ICT", 7*3600)

var thaiMonthsShort = []string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// todayBangkok is today's calendar date in Thailand.
func todayBangkok() time.Time { return dateOnly(time.Now().In(bangkok)) }

// thaiDate writes a date the way people read it in Thailand: 5 มี.ค. 2568 (Buddhist year).
func thaiDate(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), thaiMonthsShort[int(t.Month())-1], t.Year()+543)
}

func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	d := t.Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC)
}

// tenureText counts the time from `from` to `to`, e.g. "1 ปี 3 เดือน 6 วัน" (zero parts are left out).
func tenureText(from, to time.Time) string {
	from, to = dateOnly(from), dateOnly(to)
	if to.Before(from) {
		return "ยังไม่เริ่มงาน"
	}
	months := (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month())
	anchor := addMonths(from, months)
	if anchor.After(to) {
		months--
		anchor = addMonths(from, months)
	}
	days := int(to.Sub(anchor).Hours() / 24)
	var parts []string
	if y := months / 12; y > 0 {
		parts = append(parts, fmt.Sprintf("%d ปี", y))
	}
	if m := months % 12; m > 0 {
		parts = append(parts, fmt.Sprintf("%d เดือน", m))
	}
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d วัน", days))
	}
	if len(parts) == 0 {
		return "0 วัน"
	}
	return strings.Join(parts, " ")
}

// ageYears is the age in whole years on the given day.
func ageYears(birth, on time.Time) int {
	birth, on = dateOnly(birth), dateOnly(on)
	y := on.Year() - birth.Year()
	if on.Before(addMonths(birth, y*12)) {
		y--
	}
	return y
}

// empStatus: "future" before the start date, "ended" from the end date on, otherwise "active".
func empStatus(e employee, today time.Time) string {
	if e.EndDate != nil && !dateOnly(*e.EndDate).After(today) {
		return "ended"
	}
	if e.StartDate != nil && dateOnly(*e.StartDate).After(today) {
		return "future"
	}
	return "active"
}

// empTenure counts from the start date to the end date (when it has passed) or to today.
func empTenure(e employee, today time.Time) string {
	if e.StartDate == nil {
		return ""
	}
	to := today
	if e.EndDate != nil && !dateOnly(*e.EndDate).After(today) {
		to = *e.EndDate
	}
	return tenureText(*e.StartDate, to)
}

func (e employee) nameTH() string { return strings.TrimSpace(e.FirstTH + " " + e.LastTH) }
func (e employee) nameEN() string { return strings.TrimSpace(e.FirstEN + " " + e.LastEN) }

// title is the main name on the card: the Thai name, or the English one when there is no Thai name.
func (e employee) title() string {
	if n := e.nameTH(); n != "" {
		return n
	}
	if n := e.nameEN(); n != "" {
		return n
	}
	return e.EmpNo
}

type cardRow struct{ label, value string }

// cardRows lists what the card shows, in order. Empty values are left out. Extra fields the admin added
// later (and left switched on) come after the built-in ones, in the admin's order.
func cardRows(e employee, fields []empField, today time.Time) []cardRow {
	var rows []cardRow
	add := func(l, v string) {
		if strings.TrimSpace(v) != "" {
			rows = append(rows, cardRow{l, v})
		}
	}
	add("เลขพนักงาน", e.EmpNo)
	add("ชื่อเล่น", e.Nickname)
	add("ตำแหน่ง", e.Position)
	if e.BirthDate != nil {
		add("วันเกิด", fmt.Sprintf("%s (อายุ %d ปี)", thaiDate(*e.BirthDate), ageYears(*e.BirthDate, today)))
	}
	if e.StartDate != nil {
		add("วันเริ่มงาน", thaiDate(*e.StartDate))
		add("อายุงาน", empTenure(e, today))
	}
	if e.EndDate != nil {
		add("วันสิ้นสุด", thaiDate(*e.EndDate))
	}
	sorted := append([]empField(nil), fields...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Sort < sorted[j].Sort })
	for _, f := range sorted {
		if !f.ShowOnCard {
			continue
		}
		if key, ok := statusFieldKey(fields); ok && f.Key == key && strings.TrimSpace(e.Extra[key]) != "" {
			continue // shown at the top of the card
		}
		v := strings.TrimSpace(e.Extra[f.Key])
		if v == "" {
			continue
		}
		if f.Kind == "date" {
			if d, err := time.Parse("2006-01-02", v); err == nil {
				v = thaiDate(d)
			}
		}
		add(f.Label, v)
	}
	return rows
}

// empCard builds the Flex Message card for one employee.
func empCard(e employee, fields []empField, today time.Time) linebot.Message {
	status, color := "พนักงานปัจจุบัน", "#06A04A"
	switch empStatus(e, today) {
	case "ended":
		status, color = "สิ้นสุดการทำงานแล้ว", "#B4281F"
	case "future":
		status, color = "ยังไม่เริ่มงาน", "#B7791F"
	}

	// If the sheet has a "สถานะ"/"Status" column with a value, show that at the top of the card
	// instead of the automatic label, so the head and the data never disagree.
	if key, ok := statusFieldKey(fields); ok {
		if v := strings.TrimSpace(e.Extra[key]); v != "" {
			status, color = "สถานะ: "+v, "#06A04A"
			low := strings.ToLower(v)
			for _, w := range []string{"inactive", "ลาออก", "สิ้นสุด", "พ้น", "resign", "terminated", "ended"} {
				if strings.Contains(low, w) {
					color = "#B4281F"
					break
				}
			}
		}
	}

	head := []any{
		map[string]any{"type": "text", "text": status, "size": "xs", "weight": "bold", "color": color},
		map[string]any{"type": "text", "text": e.title(), "size": "xl", "weight": "bold", "wrap": true, "color": "#14301F"},
	}
	if en := e.nameEN(); en != "" && en != e.title() {
		head = append(head, map[string]any{"type": "text", "text": en, "size": "sm", "color": "#5B7667", "wrap": true})
	}

	var body []any
	for _, r := range cardRows(e, fields, today) {
		body = append(body, map[string]any{
			"type": "box", "layout": "baseline", "spacing": "sm",
			"contents": []any{
				map[string]any{"type": "text", "text": r.label, "size": "sm", "color": "#8A9A90", "flex": 3, "wrap": true},
				map[string]any{"type": "text", "text": r.value, "size": "sm", "color": "#14301F", "flex": 5, "wrap": true},
			},
		})
	}

	bubble := map[string]any{
		"type": "bubble",
		"styles": map[string]any{
			"header": map[string]any{"backgroundColor": "#E9F7EF"},
		},
		"header": map[string]any{"type": "box", "layout": "vertical", "spacing": "xs", "contents": head},
		"body":   map[string]any{"type": "box", "layout": "vertical", "spacing": "md", "contents": body},
	}
	return linebot.Flex("ข้อมูลพนักงาน: "+e.title(), bubble)
}

var (
	empLeadWords         = []string{"อยากทราบข้อมูลของ", "อยากทราบข้อมูล", "อยากทราบ", "อยากรู้ข้อมูล", "อยากดูข้อมูล", "ขอทราบข้อมูล", "ขอทราบ", "นางสาว", "นาย", "นาง", "น.ส.", "ด.ช.", "ด.ญ.", "ขอข้อมูลของ", "ขอดูข้อมูลของ", "ขอข้อมูล", "ขอดูข้อมูล", "ดูข้อมูลของ", "ดูข้อมูล", "ข้อมูลของ", "ข้อมูล", "ค้นหาพนักงาน", "หาพนักงาน", "ค้นหา", "พนักงานชื่อ", "พนักงาน", "ขอดู", "หา", "คุณ", "พี่", "น้อง", "ของ", "ขอ"}
	empTailWords         = []string{"หน่อยนะคะ", "หน่อยนะครับ", "หน่อยค่ะ", "หน่อยครับ", "หน่อย", "ด้วยค่ะ", "ด้วยครับ", "ด้วย", "นะคะ", "นะครับ", "ค่ะ", "คะ", "ครับ", "จ้า", "นะ"}
	empMenuWords         = []string{"เมนู", "menu", "help", "ช่วยเหลือ", "วิธีใช้", "ใช้ยังไง", "?"}
	empSearchPromptWords = []string{"ค้นหา", "ค้นหาพนักงาน", "หาพนักงาน", "search", "ค้น"}
	empGreetWords        = []string{"สวัสดี", "หวัดดี", "hello", "hi"}
)

func collapseSpaces(s string) string { return strings.Join(strings.Fields(s), " ") }

// empSearchWords turns what was typed ("ขอข้อมูลสมชายหน่อยค่ะ") into search words to try, best first:
// the text without polite/lead-in words, then the whole text (a name may itself start with such a word,
// so the caller must try exact matches for every word before any partial match).
func empSearchWords(text string) []string {
	full := strings.ToLower(collapseSpaces(text))
	core := full
	for changed := true; changed; {
		changed = false
		for _, w := range empLeadWords {
			if strings.HasPrefix(core, w) && len([]rune(core)) > len([]rune(w)) {
				core = strings.TrimSpace(strings.TrimPrefix(core, w))
				changed = true
				break
			}
		}
		for _, w := range empTailWords {
			if strings.HasSuffix(core, w) && len([]rune(core)) > len([]rune(w)) {
				core = strings.TrimSpace(strings.TrimSuffix(core, w))
				changed = true
				break
			}
		}
	}
	var out []string
	if core != "" {
		out = append(out, core)
	}
	if full != "" && full != core {
		out = append(out, full)
	}
	return out
}

// empIntent tells what a message is: "menu", "greet", "searchprompt" (the Rich menu search button) or "search".
func empIntent(text string) string {
	n := strings.ToLower(collapseSpaces(text))
	for _, w := range empMenuWords {
		if n == w {
			return "menu"
		}
	}
	for _, w := range empSearchPromptWords {
		if n == w {
			return "searchprompt"
		}
	}
	for _, w := range empGreetWords {
		if n == w {
			return "greet"
		}
	}
	return "search"
}

// statusFieldKey finds the extra field called "สถานะ" / "Status", if the sheet has one.
func statusFieldKey(fields []empField) (string, bool) {
	for _, f := range fields {
		switch normHeader(f.Label) {
		case "สถานะ", "status", "สถานะการทำงาน", "สถานะพนักงาน":
			return f.Key, true
		}
	}
	return "", false
}
