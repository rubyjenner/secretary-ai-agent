package server

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"secretary-ai-agent/backend/internal/linebot"
)

// maxSummaryPeople caps each list on the summary card so the message stays small.
// Anyone beyond the cap is reached through the "view all in the sheet" button.
const maxSummaryPeople = 15

// empSummaryPeople lists who joined and who left in the month (same rules as the counts).
func empSummaryPeople(emps []employee, selectedMonth time.Time) (joined, left []employee) {
	monthStart := time.Date(selectedMonth.Year(), selectedMonth.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, 0) // exclusive
	for _, e := range emps {
		if e.StartDate != nil {
			start := dateOnly(*e.StartDate)
			if !start.Before(monthStart) && start.Before(monthEnd) {
				joined = append(joined, e)
			}
		}
		if e.EndDate != nil {
			end := dateOnly(*e.EndDate)
			if !end.Before(monthStart) && end.Before(monthEnd) {
				left = append(left, e)
			}
		}
	}
	sort.SliceStable(joined, func(i, j int) bool { return joined[i].StartDate.Before(*joined[j].StartDate) })
	sort.SliceStable(left, func(i, j int) bool { return left[i].EndDate.Before(*left[j].EndDate) })
	return joined, left
}

func summaryPersonRow(e employee, date time.Time) map[string]any {
	return map[string]any{
		"type": "box", "layout": "vertical", "spacing": "none", "margin": "sm",
		"contents": []any{
			map[string]any{"type": "text", "text": e.title(), "size": "sm", "weight": "bold", "color": "#14301F", "wrap": true},
			map[string]any{"type": "text", "text": e.EmpNo + " · " + thaiDate(date), "size": "xs", "color": "#8A9A90", "wrap": true},
		},
	}
}

// summarySection is one block of the card: an icon, a title with the count, then the people.
func summarySection(icon, title, color string, count int, people []map[string]any, more int) map[string]any {
	contents := []any{
		map[string]any{
			"type": "box", "layout": "baseline", "spacing": "sm",
			"contents": []any{
				map[string]any{"type": "text", "text": icon, "size": "md", "weight": "bold", "color": color, "flex": 0},
				map[string]any{"type": "text", "text": title, "size": "md", "weight": "bold", "color": color, "flex": 1},
				map[string]any{"type": "text", "text": fmt.Sprintf("%d คน", count), "size": "md", "weight": "bold", "color": color, "align": "end", "flex": 0},
			},
		},
	}
	if count == 0 {
		contents = append(contents, map[string]any{"type": "text", "text": "ไม่มี", "size": "sm", "color": "#8A9A90", "margin": "sm"})
	}
	for _, p := range people {
		contents = append(contents, p)
	}
	if more > 0 {
		contents = append(contents, map[string]any{"type": "text", "text": fmt.Sprintf("และอีก %d คน ดูทั้งหมดในชีต", more), "size": "xs", "color": "#8A9A90", "margin": "sm", "wrap": true})
	}
	return map[string]any{"type": "box", "layout": "vertical", "spacing": "xs", "contents": contents}
}

// empSummaryCard builds the monthly summary card: total (with a link to the sheet), people who joined
// (▲, green) and people who left (▼, red) in that month, with name, employee number and date.
// sheetURL may be empty; then there is no button.
func empSummaryCard(emps []employee, selectedMonth time.Time, sheetURL string) linebot.Message {
	s := buildEmpMonthlySummaryForMonth(emps, selectedMonth)
	joined, left := empSummaryPeople(emps, selectedMonth)
	monthName := thaiMonthsShort[int(s.Month.Month())-1]
	period := fmt.Sprintf("ประจำเดือน %s %d", monthName, s.Month.Year()+543)

	rows := func(list []employee, dateOf func(employee) time.Time) ([]map[string]any, int) {
		more := 0
		if len(list) > maxSummaryPeople {
			more = len(list) - maxSummaryPeople
			list = list[:maxSummaryPeople]
		}
		out := make([]map[string]any, 0, len(list))
		for _, e := range list {
			out = append(out, summaryPersonRow(e, dateOf(e)))
		}
		return out, more
	}
	joinedRows, joinedMore := rows(joined, func(e employee) time.Time { return *e.StartDate })
	leftRows, leftMore := rows(left, func(e employee) time.Time { return *e.EndDate })

	total := map[string]any{
		"type": "box", "layout": "baseline", "spacing": "sm",
		"contents": []any{
			map[string]any{"type": "text", "text": "●", "size": "md", "weight": "bold", "color": "#14301F", "flex": 0},
			map[string]any{"type": "text", "text": "พนักงานทั้งหมด", "size": "md", "weight": "bold", "color": "#14301F", "flex": 1},
			map[string]any{"type": "text", "text": fmt.Sprintf("%d คน", s.Headcount), "size": "md", "weight": "bold", "color": "#14301F", "align": "end", "flex": 0},
		},
	}

	bubble := map[string]any{
		"type":   "bubble",
		"styles": map[string]any{"header": map[string]any{"backgroundColor": "#E9F7EF"}},
		"header": map[string]any{
			"type": "box", "layout": "vertical", "spacing": "xs",
			"contents": []any{
				map[string]any{"type": "text", "text": "รายงานสรุปพนักงาน", "size": "xs", "weight": "bold", "color": "#06A04A"},
				map[string]any{"type": "text", "text": period, "size": "xl", "weight": "bold", "color": "#14301F", "wrap": true},
			},
		},
		"body": map[string]any{
			"type": "box", "layout": "vertical", "spacing": "lg",
			"contents": []any{
				total,
				map[string]any{"type": "separator"},
				summarySection("▲", "เข้าใหม่", "#06A04A", s.Joined, joinedRows, joinedMore),
				map[string]any{"type": "separator"},
				summarySection("▼", "ออก", "#B4281F", s.Left, leftRows, leftMore),
			},
		},
	}
	if strings.TrimSpace(sheetURL) != "" {
		bubble["footer"] = map[string]any{
			"type": "box", "layout": "vertical",
			"contents": []any{
				map[string]any{
					"type": "button", "style": "secondary", "height": "sm",
					"action": map[string]any{"type": "uri", "label": "ดูทั้งหมดในชีต", "uri": sheetURL},
				},
			},
		}
	}
	return linebot.Flex("รายงานสรุปพนักงาน "+period, bubble)
}
