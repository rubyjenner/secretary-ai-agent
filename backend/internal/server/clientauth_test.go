package server

import (
	"strings"
	"testing"
)

func TestLoginTokenIsRandomAndHashed(t *testing.T) {
	a, err := newLoginToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newLoginToken()
	if a == b || len(a) < 20 || len(a) > 100 {
		t.Fatalf("tokens must be unique and within the length the redeem endpoint accepts: %q %q", a, b)
	}
	if h := hashToken(a); h == a || len(h) != 64 || h != hashToken(a) || h == hashToken(b) {
		t.Fatalf("bad hash %q", h)
	}
}

func TestQAInputClean(t *testing.T) {
	in := qaInput{Question: "  ลางาน?  ", Answer: " 3 วัน ", Category: " ลา ", Keywords: []string{" ลา ", "", "ลา", "ลาป่วย"}}
	if err := in.clean(); err != nil {
		t.Fatal(err)
	}
	if in.Question != "ลางาน?" || in.Answer != "3 วัน" || in.Category != "ลา" || len(in.Keywords) != 2 {
		t.Fatalf("not cleaned: %+v", in)
	}
	for name, bad := range map[string]qaInput{
		"empty question": {Answer: "x"},
		"empty answer":   {Question: "x"},
		"long answer":    {Question: "x", Answer: strings.Repeat("ก", maxReplyRunes+1)},
		"long question":  {Question: strings.Repeat("ก", maxQuestionRunes+1), Answer: "x"},
		"long keyword":   {Question: "x", Answer: "x", Keywords: []string{strings.Repeat("ก", maxKeywordRunes+1)}},
	} {
		if err := bad.clean(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	many := qaInput{Question: "x", Answer: "x"}
	for i := 0; i < maxKeywords+1; i++ {
		many.Keywords = append(many.Keywords, string(rune('a'+i)))
	}
	if err := many.clean(); err == nil {
		t.Error("too many keywords accepted")
	}
}
