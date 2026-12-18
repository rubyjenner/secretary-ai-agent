package server

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// "รายชื่อ": the list of everyone, a page at a time (15 per page), for the Rich menu button and the
// buttons under each page. Only name, number, nickname and position are shown; the card has the rest.

const listPageSize = 15

// folded like the message is (no tone marks, spaces or capitals), so they compare equal
func foldAll(list ...string) []string {
	out := make([]string, len(list))
	for i, w := range list {
		out[i] = foldName(w)
	}
	return out
}

var (
	listLead    = foldAll("ขอดู", "อยากดู", "ขอ", "ดู")
	listWords   = foldAll("รายชื่อพนักงาน", "รายชื่อทั้งหมด", "พนักงานทั้งหมด", "รายชื่อ", "list")
	listFillers = foldAll("รวมที่ลาออก", "รวมลาออก", "ลาออก", "รวม", "ทั้งหมด", "พนักงาน", "หน้า", "ค่ะ", "คะ", "ครับ", "หน่อย", "นะ", "ด้วย")
	listEnded   = foldAll("ลาออก", "รวม")
)

// listCmd is the text the page buttons send; parseEmpList reads it back.
func listCmd(page int, includeEnded bool) string {
	s := fmt.Sprintf("รายชื่อ หน้า %d", page)
	if includeEnded {
		s += " รวมลาออก"
	}
	return s
}

// parseEmpList tells whether a message asks for the list. "รายชื่อสมชาย" is a search, not the list.
func parseEmpList(text string) (page int, includeEnded, ok bool) {
	s := foldName(text)
	for _, w := range listLead {
		if strings.HasPrefix(s, w) {
			s = strings.TrimPrefix(s, w)
			break
		}
	}
	matched := false
	for _, w := range listWords {
		if strings.HasPrefix(s, w) {
			s = strings.TrimPrefix(s, w)
			matched = true
			break
		}
	}
	if !matched {
		return 0, false, false
	}
	for _, w := range listEnded {
		if strings.Contains(s, w) {
			includeEnded = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, w := range listFillers {
			if strings.Contains(s, w) {
				s = strings.Replace(s, w, "", 1)
				changed = true
			}
		}
	}
	page = 1
	if s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 9999 {
			return 0, false, false
		}
		page = n
	}
	return page, includeEnded, true
}

type listPage struct {
	Text  string
	Page  int
	Pages int
	Total int
}

// buildEmpList writes one page. People whose end date has passed are left out unless includeEnded.
func buildEmpList(emps []employee, page int, includeEnded bool, today time.Time) listPage {
	var rows []string
	active := 0
	for _, e := range emps {
		st := empStatus(e, today)
		if st == "ended" && !includeEnded {
			continue
		}
		if st != "ended" {
			active++
		}
		line := e.EmpNo + "  " + e.title()
		if e.Nickname != "" {
			line += " (" + e.Nickname + ")"
		}
		if e.Position != "" {
			line += " · " + e.Position
		}
		switch st {
		case "ended":
			line += " [ลาออก]"
		case "future":
			line += " [ยังไม่เริ่มงาน]"
		}
		rows = append(rows, line)
	}
	total := len(rows)
	if total == 0 {
		return listPage{Text: "ยังไม่มีพนักงานในรายชื่อค่ะ", Page: 1, Pages: 1}
	}
	pages := (total + listPageSize - 1) / listPageSize
	if page > pages {
		page = pages
	}
	if page < 1 {
		page = 1
	}
	from := (page - 1) * listPageSize
	to := from + listPageSize
	if to > total {
		to = total
	}
	head := fmt.Sprintf("รายชื่อพนักงาน (ทำงานอยู่ %d คน)", active)
	if includeEnded {
		head = fmt.Sprintf("รายชื่อพนักงาน (ทั้งหมด %d คน รวมที่ลาออก)", total)
	}
	text := fmt.Sprintf("%s หน้า %d/%d\n%s\n\nพิมพ์เลขพนักงานหรือชื่อเพื่อดูการ์ดได้เลยค่ะ", head, page, pages, strings.Join(rows[from:to], "\n"))
	return listPage{Text: text, Page: page, Pages: pages, Total: total}
}
