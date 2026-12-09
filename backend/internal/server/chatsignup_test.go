package server

import "testing"

func TestPickPackage(t *testing.T) {
	names := []string{"Starter", "Team", "Business"}
	cases := map[string]int{"1": 0, " 3 ": 2, "team": 1, "BUSINESS": 2, "0": -1, "4": -1, "xyz": -1, "": -1}
	for in, want := range cases {
		if got := pickPackage(in, names); got != want {
			t.Errorf("pickPackage(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseMembers(t *testing.T) {
	for in, want := range map[string]bool{"5": true, " 10 ": true, "0": false, "10001": false, "abc": false, "": false} {
		if _, ok := parseMembers(in); ok != want {
			t.Errorf("parseMembers(%q) ok = %v, want %v", in, ok, want)
		}
	}
}

func TestSignupHelpers(t *testing.T) {
	if !emailRe.MatchString("a@b.co") || emailRe.MatchString("a@b") || emailRe.MatchString("a b@c.co") {
		t.Error("emailRe accepts or rejects the wrong addresses")
	}
	if !isConsent(" ยินยอม ") || isConsent("ไม่") {
		t.Error("isConsent wrong")
	}
	if _, ok := cleanShortText("   "); ok {
		t.Error("blank text must be rejected")
	}
	long := ""
	for i := 0; i < 101; i++ {
		long += "ก"
	}
	if _, ok := cleanShortText(long); ok {
		t.Error("101 characters must be rejected")
	}
}
