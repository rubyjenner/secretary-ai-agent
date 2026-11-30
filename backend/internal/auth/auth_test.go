package auth

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestPBKDF2Vectors(t *testing.T) {
	// Expected values produced with Python hashlib.pbkdf2_hmac('sha256', ...).
	cases := []struct {
		pw, salt string
		iter, n  int
		want     string
	}{
		{"password", "salt", 1, 32, "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"},
		{"password", "salt", 2, 32, "ae4d0c95af6b46d32d0adff928f06dd02a303f8ef3c251dfd6e2d85a95474c43"},
		{"password", "salt", 4096, 32, "c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a"},
		{"passwordPASSWORDpassword", "saltSALTsaltSALTsaltSALTsaltSALTsalt", 4096, 40,
			"348c89dbcbd32b2f32d814b8116e84cf2b17347ebc1800181c4e2a1fb8dd53e1c635518c7dac47e9"},
		{"pw", "s", 3, 70,
			"0a3451be5767953357785e86c676a220904b2604462489b3879789764d527ed884a3c1bab7b837d63ac6c1a9c6efa935b01d7903aeb5a9eff54997b8b11a1ea32500d7f6fbfb"},
	}
	for _, c := range cases {
		got := hex.EncodeToString(pbkdf2SHA256([]byte(c.pw), []byte(c.salt), c.iter, c.n))
		if got != c.want {
			t.Errorf("pbkdf2(%q,%q,%d,%d) = %s, want %s", c.pw, c.salt, c.iter, c.n, got, c.want)
		}
	}
}

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword("correct horse battery", h) {
		t.Error("correct password rejected")
	}
	if VerifyPassword("wrong password!!", h) {
		t.Error("wrong password accepted")
	}
	if VerifyPassword("x", "garbage") || VerifyPassword("x", "pbkdf2-sha256$0$AA$AA") {
		t.Error("malformed hash accepted")
	}
	h2, _ := HashPassword("correct horse battery")
	if h == h2 {
		t.Error("two hashes of the same password are identical (salt not random)")
	}
}

func TestTokenSignVerify(t *testing.T) {
	key := DeriveKey([]byte("master"), "jwt")
	now := time.Unix(1_000_000, 0)
	tok, err := Sign(key, Claims{Sub: "abc", Role: "platform", Iat: now.Unix(), Exp: now.Add(time.Hour).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Verify(key, tok, now)
	if err != nil || c.Sub != "abc" || c.Role != "platform" {
		t.Fatalf("verify failed: %v %+v", err, c)
	}
	if _, err := Verify(key, tok, now.Add(2*time.Hour)); err != ErrExpiredToken {
		t.Errorf("expired token: got %v", err)
	}
	if _, err := Verify(DeriveKey([]byte("other"), "jwt"), tok, now); err != ErrInvalidToken {
		t.Errorf("wrong key: got %v", err)
	}
	parts := strings.Split(tok, ".")
	tampered := parts[0] + "." + parts[1] + "x." + parts[2]
	if _, err := Verify(key, tampered, now); err != ErrInvalidToken {
		t.Errorf("tampered payload: got %v", err)
	}
	// alg=none style token must be rejected
	none := "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0." + parts[1] + "."
	if _, err := Verify(key, none, now); err != ErrInvalidToken {
		t.Errorf("alg none: got %v", err)
	}
	if _, err := Verify(key, "a.b", now); err != ErrInvalidToken {
		t.Errorf("malformed: got %v", err)
	}
}
