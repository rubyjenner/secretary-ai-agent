package server

import "testing"

var testPkgs = []string{"Starter", "Team", "Business"}

func TestDetectStoreIntent(t *testing.T) {
	cases := []struct {
		text string
		want storeIntent
		pkg  int
	}{
		{"ราคาเท่าไหร่", storePackages, -1},
		{"มีแพ็คเก็จอะไรบ้าง", storePackages, -1},
		{"แพคเกจ", storePackages, -1},
		{"Starter กับ Team ต่างกันยังไง", storePackages, -1},
		{"Team ราคาเท่าไหร่คะ", storePackages, -1},
		{"เลือกstarter", storeSignup, 0},
		{"เลือก starter ค่ะ", storeSignup, 0},
		{"สนใจ team", storeSignup, 1},
		{"Business", storeSignup, 2},
		{"stater", storeSignup, 0}, // one typo
		{"อยากสมัคร", storeSignup, -1},
		{"ขอลงทะเบียนหน่อย", storeSignup, -1},
		{"อยากใช้บริการค่ะ", storeSignup, -1},
		{"สมัครยังไง", storeInfo, -1},
		{"ขั้นตอนเป็นยังไง", storeInfo, -1},
		{"เลขา AI คืออะไร", storeInfo, -1},
		{"ทำอะไรได้บ้าง", storeInfo, -1},
		{"โอนแล้วค่ะ", storePaidClaim, -1},
		{"จ่ายเงินแล้วนะคะ", storePaidClaim, -1},
		{"จ่ายเงินยังไง", storePayment, -1},
		{"ขอ QR หน่อย", storePayment, -1},
		{"เลขบัญชีอะไร", storePayment, -1},
		{"ต้องรอด้วยหรอ", storeWait, -1},
		{"ใช้เวลากี่วัน", storeWait, -1},
		{"ถึงไหนแล้วคะ", storeStatus, -1},
		{"เช็คสถานะหน่อย", storeStatus, -1},
		{"ขอคุยกับเจ้าหน้าที่", storeContact, -1},
		{"มีปัญหาค่ะ", storeContact, -1},
		{"ไม่สนใจค่ะ", storeDecline, -1},
		{"ไว้ก่อนนะคะ", storeDecline, -1},
		{"สวัสดีค่ะ", storeGreeting, -1},
		{"ขอบคุณค่ะ", storeThanks, -1},
		{"เมนู", storeMenu, -1},
		{"asdfgh", storeNone, -1},
		{"", storeNone, -1},
	}
	for _, c := range cases {
		got, pkg := detectStoreIntent(c.text, testPkgs)
		if got != c.want || pkg != c.pkg {
			t.Errorf("detectStoreIntent(%q) = (%d,%d), want (%d,%d)", c.text, got, pkg, c.want, c.pkg)
		}
	}
}

func TestFlexibleAnswers(t *testing.T) {
	for in, want := range map[string]int{"เลือก starter": 0, "เอาข้อ 2": 1, "2 ค่ะ": 1, "แพ็กเกจ business ค่ะ": 2, "Starter กับ Team": -1, "เอา 2 คน": -1, "5": -1} {
		if got := pickPackage(in, testPkgs); got != want {
			t.Errorf("pickPackage(%q) = %d, want %d", in, got, want)
		}
	}
	for in, want := range map[string]bool{"10 คน": true, "ประมาณ 20 คนค่ะ": true, "5-10": false, "หลายคน": false} {
		if _, ok := parseMembers(in); ok != want {
			t.Errorf("parseMembers(%q) = %v, want %v", in, ok, want)
		}
	}
	for _, in := range []string{"ยินยอมค่ะ", "ตกลง", "โอเค", "ok", "ได้เลย"} {
		if !isConsent(in) {
			t.Errorf("isConsent(%q) should be true", in)
		}
	}
	for _, in := range []string{"ไม่ยินยอม", "ไม่", "ไม่ตกลง"} {
		if isConsent(in) {
			t.Errorf("isConsent(%q) should be false", in)
		}
	}
	if !isCancel("ยกเลิกค่ะ") || !isCancel("ไม่เอาแล้ว") || isCancel("ABC เลิกสุข") {
		t.Error("isCancel wrong")
	}
	if got := extractEmail("อีเมลคือ me@example.com ค่ะ"); got != "me@example.com" {
		t.Errorf("extractEmail = %q", got)
	}
	if got := stripLead("ชื่อทีม ABC Shop"); got != "ABC Shop" {
		t.Errorf("stripLead = %q", got)
	}
	if got := stripLead("ชื่อทีม"); got != "ชื่อทีม" {
		t.Errorf("stripLead keeps a bare lead-in, got %q", got)
	}
}
