package server

import "testing"

func TestSessionSub(t *testing.T) {
	const cid = "11111111-1111-1111-1111-111111111111"
	const mid = "22222222-2222-2222-2222-222222222222"

	if got := sessionSub(cid, ""); got != cid {
		t.Errorf("owner subject = %q, want the client id only", got)
	}
	if c, m := parseSessionSub(cid); c != cid || m != "" {
		t.Errorf("owner subject parsed as (%q,%q)", c, m)
	}

	sub := sessionSub(cid, mid)
	if c, m := parseSessionSub(sub); c != cid || m != mid {
		t.Errorf("co-admin subject %q parsed as (%q,%q), want (%q,%q)", sub, c, m, cid, mid)
	}
	// anything odd must never parse into a client id that is not the part before the first "|"
	if c, _ := parseSessionSub("|" + mid); c != "" {
		t.Errorf("subject without a client id parsed a client %q", c)
	}
}

func TestCanWeb(t *testing.T) {
	cases := []struct {
		name string
		u    secUser
		want bool
	}{
		{"owner", secUser{role: roleOwner}, true},
		{"plain member", secUser{role: roleMember}, false},
		{"co-admin", secUser{role: roleMember, admin: true}, true},
		{"switched-off member keeps no access", secUser{role: roleBlocked, admin: true}, false},
		{"not a member", secUser{role: roleNone, admin: true}, false},
	}
	for _, c := range cases {
		if got := c.u.canWeb(); got != c.want {
			t.Errorf("%s: canWeb() = %v, want %v", c.name, got, c.want)
		}
	}
}
