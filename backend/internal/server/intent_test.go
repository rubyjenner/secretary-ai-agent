package server

import (
	"reflect"
	"sort"
	"testing"

	"secretary-ai-agent/backend/internal/qamatch"
)

func TestDetectIntent(t *testing.T) {
	cases := []struct {
		text string
		want intent
	}{
		{"มีคอร์สอะไรบ้าง", intentTraining},
		{"ดูโปรโมชั่น", intentCampaign},
		{"แคมเปนมีอะไรบ้าง", intentCampaign}, // one typo
		{"ขอไฟล์เอกสาร", intentDocuments},
		{"ติดตามใบสมัคร", intentApplication},
		{"ขอจองนัด", intentAppointment},
		{"ทำอะไรได้บ้าง", intentMenu},
		{"ทำไรได้บ้างอะ", intentMenu}, // spoken short form + trailing "อะ"
		{"ทำไรได้บ้างอ่ะ", intentMenu},
		{"ช่วยไรได้บ้างน้า", intentMenu},
		{"ใช้ไงอะ", intentMenu},
		{"มีอะไรบ้าง", intentMenu},
		{"ที่ออฟฟิศมีอะไรบ้าง", intentNone}, // long and vague: a team question, not the menu
		{"ทไฤรุดับ้างอะ", intentNone},       // keyboard in the wrong language: nothing to guess
		{"สวัสดีครับ", intentGreeting},
		{"สวัสดีค่ะเลขา", intentGreeting},
		{"ขอบคุณค่ะ", intentThanks},
		{"นัดหมายอบรม", intentAmbiguous},
		{"ขอลาไปอบรมต้องทำยังไง", intentNone}, // the team's own rule: Q&A, not a menu
		{"ราคาสินค้าใหม่เท่าไหร่", intentNone},
		{"โบนัสทีม X ออกเมื่อไหร่", intentNone},
		{"", intentNone},
	}
	for _, c := range cases {
		if got, _ := detectIntent(c.text); got != c.want {
			t.Errorf("detectIntent(%q) = %d, want %d", c.text, got, c.want)
		}
	}
}

func TestAmbiguousNames(t *testing.T) {
	_, names := detectIntent("นัดหมายอบรม")
	sort.Strings(names)
	if want := []string{"Appointment", "Training"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
}

func TestFuzzy(t *testing.T) {
	if !fuzzyContains("แคมเปนใหม่", "แคมเปญ") {
		t.Error("one wrong letter should still match")
	}
	if fuzzyContains("อบรม", "อบรมใหญ่") {
		t.Error("short keywords are not fuzzy")
	}
	if !levWithin1([]rune("abc"), []rune("abd")) || levWithin1([]rune("abc"), []rune("xyz")) {
		t.Error("levWithin1 wrong")
	}
}

// Menu words and owner commands must be the whole message, but punctuation, spaces and polite endings
// around them are ignored (a stray quote copied from a chat used to make "เข้าเว็บ" unrecognised).
func TestCommandNormalisation(t *testing.T) {
	cases := map[string]string{
		"เข้าเว็บ\"":     "เข้าเว็บ",
		"“เข้าเว็บ”":     "เข้าเว็บ",
		" เข้าเว็บ ค่ะ ": "เข้าเว็บ",
		"เข้าเว็บนะคะ":   "เข้าเว็บ",
		"เชิญสมาชิก!":    "เชิญสมาชิก",
		"Sales Campaign": "salescampaign",
		"Q&A":            "qa",
		"Q & A":          "qa",
		"เมนู?":          "เมนู",
	}
	for in, want := range cases {
		if got := qamatch.Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
	// a sentence that merely contains the command word is not the command
	for _, in := range []string{"ขอเข้าเว็บหน่อยได้ไหม", "อยากเชิญสมาชิกใหม่ทำยังไง", "เข้าเว็บยังไง"} {
		got := qamatch.Normalize(in)
		if got == "เข้าเว็บ" || got == "เชิญสมาชิก" {
			t.Errorf("Normalize(%q) = %q must not equal a command", in, got)
		}
	}
}
