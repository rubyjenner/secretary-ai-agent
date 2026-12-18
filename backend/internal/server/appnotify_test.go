package server

import (
	"strings"
	"testing"
)

func TestApplicationStatusMessage(t *testing.T) {
	got := applicationStatusMessage("fa_prime", "approved", "ยินดีด้วยค่ะ")
	for _, want := range []string{"สมัครเข้าโครงการ FA Prime", "สถานะ: ผ่าน", "หมายเหตุ: ยินดีด้วยค่ะ", "เมนู Application"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if got := applicationStatusMessage("ic_exam", "reviewing", "  "); strings.Contains(got, "หมายเหตุ") || !strings.Contains(got, "สถานะ: กำลังตรวจ") {
		t.Errorf("no-note message wrong: %q", got)
	}
	long := strings.Repeat("ก", 500)
	if got := applicationStatusMessage("agent_exam", "rejected", long); strings.Count(got, "ก") != 300 {
		t.Errorf("note not cut to 300 characters: %d", strings.Count(got, "ก"))
	}
	if got := applicationStatusMessage("unknown", "weird", ""); !strings.Contains(got, "ใบสมัครของคุณ") || !strings.Contains(got, "สถานะ: weird") {
		t.Errorf("fallback wrong: %q", got)
	}
}
