package server

import "testing"

func TestOwnerCommandWords(t *testing.T) {
	for _, w := range []string{"เข้าเว็บ", "ตั้งค่า", "login", "เปิดเว็บ"} {
		if !isLoginWord(w) {
			t.Errorf("isLoginWord(%q) should be true", w)
		}
	}
	for _, w := range []string{"เชิญสมาชิก", "เพิ่มสมาชิก", "รหัสเชิญ"} {
		if !isInviteWord(w) {
			t.Errorf("isInviteWord(%q) should be true", w)
		}
	}
	for _, w := range []string{"ลางานกี่วัน", "เมนู", ""} {
		if isLoginWord(w) || isInviteWord(w) {
			t.Errorf("%q must not be a command word", w)
		}
	}
}
