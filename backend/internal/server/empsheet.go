package server

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Employee data lives in a Google Sheet: the first row holds the column titles, one employee per row.
// Known titles (เลขพนักงาน, ชื่อ, นามสกุล, ชื่อเล่น, ตำแหน่ง, วันเกิด, วันเริ่มงาน, วันสิ้นสุด and English
// equivalents) fill the card's main parts. EVERY OTHER column with a title is shown on the card too,
// in column order, with its title as the label. So adding a column to the sheet adds it to the card.
// A title starting with # or _ keeps that column private (never shown). "อายุงาน" is ignored: it is calculated.

type empRole int

const (
	empRoleNone empRole = iota
	empRoleEmpNo
	empRoleFirstTH
	empRoleLastTH
	empRoleFirstEN
	empRoleLastEN
	empRoleNick
	empRolePosition
	empRoleBirth
	empRoleStart
	empRoleEnd
	empRoleIgnore
)

var headerAliases = map[empRole][]string{
	empRoleEmpNo:    {"เลขพนักงาน", "รหัสพนักงาน", "เลขที่พนักงาน", "รหัส", "empno", "empid", "employeeid", "employeeno", "employeenumber", "id"},
	empRoleFirstTH:  {"ชื่อ", "ชื่อไทย", "ชื่อจริง", "ชื่อภาษาไทย", "ชื่อ(ไทย)", "firstnameth", "firstnamethai", "thaifirstname"},
	empRoleLastTH:   {"นามสกุล", "นามสกุลไทย", "นามสกุลภาษาไทย", "นามสกุล(ไทย)", "lastnameth", "lastnamethai", "thailastname", "surnameth"},
	empRoleFirstEN:  {"firstname", "firstnameen", "firstnameeng", "firstnameenglish", "ชื่ออังกฤษ", "ชื่อภาษาอังกฤษ", "ชื่อ(อังกฤษ)", "ชื่อeng", "englishfirstname"},
	empRoleLastEN:   {"lastname", "lastnameen", "lastnameeng", "lastnameenglish", "surname", "นามสกุลอังกฤษ", "นามสกุลภาษาอังกฤษ", "นามสกุล(อังกฤษ)", "นามสกุลeng", "englishlastname"},
	empRoleNick:     {"ชื่อเล่น", "nickname", "nick"},
	empRolePosition: {"ตำแหน่ง", "position", "jobtitle", "title"},
	empRoleBirth:    {"วันเกิด", "วันที่เกิด", "birthday", "birthdate", "dateofbirth", "dob"},
	empRoleStart:    {"วันเริ่มงาน", "วันที่เริ่มงาน", "วันเข้างาน", "startdate", "hiredate", "datejoined", "joindate"},
	empRoleEnd:      {"วันสิ้นสุด", "วันที่สิ้นสุด", "วันลาออก", "วันสิ้นสุดการทำงาน", "enddate", "resigndate", "terminationdate"},
	empRoleIgnore:   {"อายุงาน", "tenure", "อายุ", "age", "จำนวนปีการทำงาน", "จำนวนปีการทำงานจนถึงปัจจุบัน", "จำนวนปีที่ทำงาน", "yearsofservice"},
}

var headerRole = func() map[string]empRole {
	m := map[string]empRole{}
	for role, names := range headerAliases {
		for _, n := range names {
			m[normHeader(n)] = role
		}
	}
	return m
}()

// normHeader makes titles comparable: lower case, no spaces, brackets, dots, dashes or underscores.
func normHeader(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch r {
		case ' ', '\t', '\n', '(', ')', '[', ']', '.', '-', '_', ':', '/', '*':
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// empData is one reading of the sheet.
type empData struct {
	Emps    []employee
	Fields  []empField // the extra columns, in column order
	Headers []string
	Warn    []string // things the admin should fix in the sheet
}

var (
	reDateYMD = regexp.MustCompile(`^(\d{4})[/.\-](\d{1,2})[/.\-](\d{1,2})$`)
	reDateDMY = regexp.MustCompile(`^(\d{1,2})[/.\-](\d{1,2})[/.\-](\d{4})$`)
)

func mkDate(y, m, d int) *time.Time {
	if y > 2400 { // Buddhist year
		y -= 543
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if y < 1900 || y > 2200 || t.Day() != d || int(t.Month()) != m {
		return nil
	}
	return &t
}

// parseSheetDate understands what a sheet cell can hold: a real date (serial number from the API),
// 2024-01-15, 15/01/2024 or 15/01/2567 (day first, Buddhist year accepted).
func parseSheetDate(raw any, shown string) *time.Time {
	if f, ok := raw.(float64); ok && f > 1 && f < 100000 {
		t := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(f))
		return &t
	}
	s := strings.TrimSpace(shown)
	if s == "" {
		if rs, ok := raw.(string); ok {
			s = strings.TrimSpace(rs)
		}
	}
	if m := reDateYMD.FindStringSubmatch(s); m != nil {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		return mkDate(y, mo, d)
	}
	if m := reDateDMY.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		return mkDate(y, mo, d)
	}
	return nil
}

func cellText(rows [][]any, r, c int) string {
	if r >= len(rows) || c >= len(rows[r]) || rows[r][c] == nil {
		return ""
	}
	switch v := rows[r][c].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strings.TrimSpace(strconv.FormatFloat(v, 'f', -1, 64))
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func cellRaw(rows [][]any, r, c int) any {
	if r >= len(rows) || c >= len(rows[r]) {
		return nil
	}
	return rows[r][c]
}

// parseEmpSheet turns the sheet into employees. shown = values as displayed, raw = real values (dates as numbers).
func parseEmpSheet(shown, raw [][]any) (*empData, error) {
	if len(shown) == 0 {
		return nil, errors.New("ชีตว่าง: แถวแรกต้องเป็นหัวคอลัมน์")
	}
	roles := map[empRole]int{}
	type extraCol struct {
		idx   int
		label string
	}
	var extras []extraCol
	d := &empData{}
	for c := range shown[0] {
		title := cellText(shown, 0, c)
		d.Headers = append(d.Headers, title)
		if title == "" || strings.HasPrefix(title, "#") || strings.HasPrefix(title, "_") {
			continue
		}
		role := headerRole[normHeader(title)]
		if role == empRoleIgnore {
			continue
		}
		if role != empRoleNone {
			if _, dup := roles[role]; !dup {
				roles[role] = c
				continue
			}
			d.Warn = append(d.Warn, fmt.Sprintf("หัวคอลัมน์ซ้ำ: \"%s\" (ใช้คอลัมน์แรก)", title))
			continue
		}
		extras = append(extras, extraCol{c, title})
	}
	if _, ok := roles[empRoleEmpNo]; !ok {
		return nil, errors.New("ไม่พบคอลัมน์ \"เลขพนักงาน\" ในแถวแรกของชีต")
	}
	_, th := roles[empRoleFirstTH]
	_, en := roles[empRoleFirstEN]
	if !th && !en {
		return nil, errors.New("ไม่พบคอลัมน์ \"ชื่อ\" (ไทย) หรือ \"First name\" (อังกฤษ) ในแถวแรกของชีต")
	}
	for i, x := range extras {
		d.Fields = append(d.Fields, empField{Key: strconv.Itoa(x.idx), Label: x.label, Kind: "text", Sort: i, ShowOnCard: true})
	}

	get := func(r int, role empRole) string {
		c, ok := roles[role]
		if !ok {
			return ""
		}
		return cellText(shown, r, c)
	}
	date := func(r int, role empRole) *time.Time {
		c, ok := roles[role]
		if !ok {
			return nil
		}
		return parseSheetDate(cellRaw(raw, r, c), cellText(shown, r, c))
	}
	seen := map[string]int{}
	for r := 1; r < len(shown); r++ {
		e := employee{
			ID: strconv.Itoa(r + 1), EmpNo: get(r, empRoleEmpNo),
			FirstTH: get(r, empRoleFirstTH), LastTH: get(r, empRoleLastTH), FirstEN: get(r, empRoleFirstEN), LastEN: get(r, empRoleLastEN),
			Nickname: get(r, empRoleNick), Position: get(r, empRolePosition),
			BirthDate: date(r, empRoleBirth), StartDate: date(r, empRoleStart), EndDate: date(r, empRoleEnd),
			Extra: map[string]string{},
		}
		if e.EmpNo == "" && e.FirstTH == "" && e.FirstEN == "" {
			continue // empty row
		}
		if e.EmpNo == "" {
			d.Warn = append(d.Warn, fmt.Sprintf("แถว %d ไม่มีเลขพนักงาน (ข้ามแถวนี้)", r+1))
			continue
		}
		key := strings.ToLower(e.EmpNo)
		if first, dup := seen[key]; dup {
			d.Warn = append(d.Warn, fmt.Sprintf("เลขพนักงาน %s ซ้ำ (แถว %d และ %d)", e.EmpNo, first, r+1))
		} else {
			seen[key] = r + 1
		}
		for _, x := range extras {
			if v := cellText(shown, r, x.idx); v != "" {
				e.Extra[strconv.Itoa(x.idx)] = v
			}
		}
		d.Emps = append(d.Emps, e)
	}
	return d, nil
}

// empStore keeps the last reading of the sheet for a minute so each chat message does not call Google.
// If Google cannot be reached it keeps serving the last good reading.
type empStore struct {
	client *sheetsClient
	ttl    time.Duration

	mu   sync.Mutex
	data *empData
	at   time.Time
}

func newEmpStore(c *sheetsClient) *empStore { return &empStore{client: c, ttl: time.Minute} }

func (st *empStore) configured() bool { return st != nil && st.client != nil }

// get returns the cached reading, or reads the sheet again when it is older than the ttl.
func (st *empStore) get(ctx context.Context) (*empData, error) {
	if !st.configured() {
		return nil, errors.New("ยังไม่ได้เชื่อมต่อ Google Sheet")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.data != nil && time.Since(st.at) < st.ttl {
		return st.data, nil
	}
	d, err := st.read(ctx)
	if err != nil {
		if st.data != nil {
			return st.data, nil
		}
		return nil, err
	}
	st.data, st.at = d, time.Now()
	return d, nil
}

// refresh always reads the sheet (used by the admin "test" button) and fails with the real reason.
func (st *empStore) refresh(ctx context.Context) (*empData, error) {
	if !st.configured() {
		return nil, errors.New("ยังไม่ได้เชื่อมต่อ Google Sheet")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	d, err := st.read(ctx)
	if err != nil {
		return nil, err
	}
	st.data, st.at = d, time.Now()
	return d, nil
}

func (st *empStore) read(ctx context.Context) (*empData, error) {
	shown, err := st.client.values(ctx, "FORMATTED_VALUE")
	if err != nil {
		return nil, err
	}
	raw, err := st.client.values(ctx, "UNFORMATTED_VALUE")
	if err != nil {
		return nil, err
	}
	return parseEmpSheet(shown, raw)
}
