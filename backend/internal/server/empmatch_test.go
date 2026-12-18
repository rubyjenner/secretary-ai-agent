package server

import (
	"strings"
	"testing"
)

func testPeople() []employee {
	return []employee{
		{EmpNo: "EMP001", FirstTH: "สมชาย", LastTH: "ใจดี", FirstEN: "A", LastEN: "test", Nickname: "ชาย"},
		{EmpNo: "EMP002", FirstTH: "สมหญิง", LastTH: "รักงาน", FirstEN: "B", LastEN: "test", Nickname: "หญิง"},
		{EmpNo: "EMP003", FirstTH: "สมหมาย", LastTH: "ตั้งใจ", FirstEN: "B", LastEN: "tester", Nickname: "หมาย"},
		{EmpNo: "EMP004", FirstTH: "สมหญิง", LastTH: "ใจดี", FirstEN: "Anna", LastEN: "Lee", Nickname: "ก"},
	}
}

func nos(m empMatch) string {
	var s []string
	for _, e := range m.People {
		s = append(s, e.EmpNo)
	}
	return strings.Join(s, ",")
}

func TestMatchEmployees(t *testing.T) {
	p := testPeople()
	cases := []struct {
		text  string
		want  string
		exact bool
	}{
		{"สมชาย", "EMP001", true},
		{"สมชาย ใจดี", "EMP001", true}, // full name beats EMP004 who only shares ใจดี
		{"อยากทราบข้อมูลนายสมชายหน่อยค่ะ", "EMP001", true},
		{"ขอข้อมูล สมชาย หน่อยค่ะ", "EMP001", true},
		{"สมหญิง", "EMP002,EMP004", true}, // two people: buttons
		{"สมหญิง รักงาน", "EMP002", true},
		{"EMP001", "EMP001", true},
		{"emp003", "EMP003", true},
		{"Anna", "EMP004", true},
		{"anna lee", "EMP004", true},
		{"ก", "EMP004", true}, // 1-letter nickname: whole message only
		{"ขอข้อมูลก", "EMP004", true},
		{"กินข้าวหรือยัง", "", false},     // contains ก but is not the whole message
		{"สมญิง", "EMP002,EMP004", false}, // letter missing: ask first
		{"สมชย", "EMP001", false},
		{"สมชาาย", "EMP001", false}, // extra letter
		{"สมชยา", "EMP001", false},  // swapped letters
		{"EMP005", "", false},       // numbers are never matched loosely
		{"สวัสดีตอนเช้า", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		m := matchEmployees(p, c.text)
		if nos(m) != c.want || (c.want != "" && m.Exact != c.exact) {
			t.Errorf("matchEmployees(%q) = [%s] exact=%v, want [%s] exact=%v", c.text, nos(m), m.Exact, c.want, c.exact)
		}
	}
}

func TestMatchToneAndLimit(t *testing.T) {
	p := []employee{{EmpNo: "E1", FirstTH: "มานี้", LastTH: "ดีมาก"}}
	if m := matchEmployees(p, "มานี"); nos(m) != "E1" || !m.Exact {
		t.Errorf("tone marks must not matter: %v", nos(m))
	}
	var many []employee
	for i := 0; i < 8; i++ {
		many = append(many, employee{EmpNo: "N" + string(rune('0'+i)), FirstTH: "สมศรี", LastTH: "นามสกุล" + string(rune('A'+i))})
	}
	m := matchEmployees(many, "สมศรี")
	if len(m.People) != maxPick || !m.More {
		t.Errorf("more than %d people should be cut with More set: got %d more=%v", maxPick, len(m.People), m.More)
	}
}

func TestWithinOneEdit(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"สมหญิง", "สมญิง", true}, {"abc", "abc", true}, {"abc", "abd", true}, {"abc", "acb", true},
		{"abc", "ab", true}, {"abc", "xbcd", false}, {"abc", "bca", false}, {"abcd", "badc", false}, {"a", "abc", false},
	}
	for _, c := range cases {
		if got := withinOneEdit([]rune(c.a), []rune(c.b)); got != c.want {
			t.Errorf("withinOneEdit(%q,%q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestMatchPrefixAndTypos(t *testing.T) {
	p := []employee{
		{EmpNo: "E1", FirstTH: "สมชาย", LastTH: "ใจดี", FirstEN: "Somchai"},
		{EmpNo: "E2", FirstTH: "สมหญิง", LastTH: "รักงาน"},
		{EmpNo: "E3", FirstTH: "สมรัก", LastTH: "มั่นคง", Nickname: "รัก"},
		{EmpNo: "E4", FirstTH: "วิชัย", LastTH: "สมบูรณ์"},
		{EmpNo: "E5", FirstTH: "อนงค์", LastTH: "ดีเลิศ", FirstEN: "Anong"},
	}
	// "สม": the beginning of a name -> a list to pick from (first names first), never a card
	m := matchEmployees(p, "สม")
	if nos(m) != "E1,E2,E3,E4" || m.Exact || !m.Prefix || m.Total != 4 {
		t.Errorf("prefix สม: [%s] exact=%v prefix=%v total=%d", nos(m), m.Exact, m.Prefix, m.Total)
	}
	if m := matchEmployees(p, "สมห"); nos(m) != "E2" || m.Exact || !m.Prefix {
		t.Errorf("prefix สมห: [%s] exact=%v", nos(m), m.Exact)
	}
	if m := matchEmployees(p, "ขอข้อมูลสมช"); nos(m) != "E1" || m.Exact {
		t.Errorf("prefix inside a request: [%s] exact=%v", nos(m), m.Exact)
	}
	if m := matchEmployees(p, "an"); nos(m) != "E5" || m.Exact {
		t.Errorf("english prefix: [%s]", nos(m))
	}
	if m := matchEmployees(p, "ส"); len(m.People) != 0 {
		t.Errorf("one letter must not list people: [%s]", nos(m))
	}
	// typo in a name: ask first
	if m := matchEmployees(p, "สำรัก"); nos(m) != "E3" || m.Exact || m.Prefix {
		t.Errorf("สำรัก: [%s] exact=%v", nos(m), m.Exact)
	}
	if m := matchEmployees(p, "สมรัก"); nos(m) != "E3" || !m.Exact {
		t.Errorf("สมรัก exact: [%s] exact=%v", nos(m), m.Exact)
	}
	// typo in first name but last name exact: the right person, still asked to confirm
	if m := matchEmployees(p, "สมชย ใจดี"); nos(m) != "E1" || m.Exact {
		t.Errorf("สมชย ใจดี: [%s] exact=%v", nos(m), m.Exact)
	}
	// last name only (a surname that is also someone's first-name beginning must not outrank an exact full name)
	if m := matchEmployees(p, "วิชัย สมบูรณ์"); nos(m) != "E4" || !m.Exact {
		t.Errorf("วิชัย สมบูรณ์: [%s] exact=%v", nos(m), m.Exact)
	}
	// many people with the same beginning: at most maxPick, with the real count
	var many []employee
	for i := 0; i < 9; i++ {
		many = append(many, employee{EmpNo: "M" + string(rune('0'+i)), FirstTH: "สมศรี", LastTH: "ก" + string(rune('A'+i))})
	}
	if m := matchEmployees(many, "สมศ"); len(m.People) != maxPick || m.Total != 9 || !m.More {
		t.Errorf("many: %d people total=%d more=%v", len(m.People), m.Total, m.More)
	}
}

func TestMatchTypoInUnfinishedName(t *testing.T) {
	p := []employee{
		{EmpNo: "E1", FirstTH: "สมชาย", LastTH: "ใจดี"},
		{EmpNo: "E2", FirstTH: "สมหญิง", LastTH: "รักงาน"},
		{EmpNo: "E3", FirstTH: "สมรัก", LastTH: "มีนา", Nickname: "รัก"},
	}
	// the case from the chat test: "สมรำ" for สมรัก (wrong letter AND not finished)
	if m := matchEmployees(p, "สมรำ"); nos(m) != "E3" || m.Exact || m.Prefix {
		t.Errorf("สมรำ: [%s] exact=%v prefix=%v", nos(m), m.Exact, m.Prefix)
	}
	if m := matchEmployees(p, "สมหยิ"); nos(m) != "E2" || m.Exact {
		t.Errorf("สมหยิ: [%s]", nos(m))
	}
	if m := matchEmployees(p, "ขอข้อมูลสมรำ"); nos(m) != "E3" {
		t.Errorf("inside a request: [%s]", nos(m))
	}
	// two letters are too few to guess from
	if m := matchEmployees(p, "สพ"); len(m.People) != 0 {
		t.Errorf("สพ: [%s]", nos(m))
	}
	if m := matchEmployees(p, "xyz"); len(m.People) != 0 {
		t.Errorf("xyz: [%s]", nos(m))
	}
}
