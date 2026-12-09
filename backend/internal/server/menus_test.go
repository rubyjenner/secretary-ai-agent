package server

import "testing"

func TestApplicationTypeFromText(t *testing.T) {
	cases := map[string]string{
		"สมัครสอบตัวแทน":               "agent_exam",
		"สมัครเข้าโครงการ FA Prime":    "fa_prime",
		"สมัครเข้าโครงการ FA Standard": "fa_standard",
		"สมัครเรียน IC license":        "ic_course",
		"สมัครสอบ IC license":          "ic_exam",
		"ขอถามเรื่องสมัครสอบตัวแทน":    "",
	}
	for input, want := range cases {
		if got := applicationTypeFromText(input); got != want {
			t.Errorf("applicationTypeFromText(%q)=%q want %q", input, got, want)
		}
	}
}
