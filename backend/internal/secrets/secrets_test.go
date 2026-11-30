package secrets

import (
	"strings"
	"testing"
)

func testKey() []byte {
	k := make([]byte, 32)
	for i := range k {
		k[i] = byte(i + 1)
	}
	return k
}

func TestEncryptDecrypt(t *testing.T) {
	if err := Init(testKey()); err != nil {
		t.Fatal(err)
	}
	enc, err := Encrypt("channel-secret-123")
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(enc) || strings.Contains(enc, "channel-secret-123") {
		t.Fatalf("not encrypted: %s", enc)
	}
	enc2, _ := Encrypt("channel-secret-123")
	if enc == enc2 {
		t.Error("same ciphertext twice (nonce reused)")
	}
	got, err := Decrypt(enc)
	if err != nil || got != "channel-secret-123" {
		t.Fatalf("decrypt: %q %v", got, err)
	}
	if _, err := Decrypt("plain-text"); err == nil {
		t.Error("plaintext accepted")
	}
	tampered := enc[:len(enc)-2] + "AA"
	if _, err := Decrypt(tampered); err == nil {
		t.Error("tampered ciphertext accepted")
	}

	other := testKey()
	other[0] ^= 0xff
	if err := Init(other); err != nil {
		t.Fatal(err)
	}
	if _, err := Decrypt(enc); err == nil {
		t.Error("decrypted with the wrong key")
	}
}

func TestParseKey(t *testing.T) {
	good := []string{
		"000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f",
		"AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=",
	}
	for _, g := range good {
		if b, err := ParseKey(g); err != nil || len(b) != 32 {
			t.Errorf("ParseKey(%q) = %v, %v", g, b, err)
		}
	}
	for _, bad := range []string{"", "change-me-32-bytes-change-me-32-by", "abcd", "short"} {
		if _, err := ParseKey(bad); err == nil {
			t.Errorf("ParseKey(%q) accepted", bad)
		}
	}
}
