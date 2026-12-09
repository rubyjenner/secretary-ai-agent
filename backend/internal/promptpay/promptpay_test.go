package promptpay

import (
	"fmt"
	"strings"
	"testing"
)

func TestCRC16Standard(t *testing.T) {
	if got := CRC16([]byte("123456789")); got != 0x29B1 { // standard CRC-16/CCITT-FALSE check value
		t.Fatalf("crc = %04X", got)
	}
}

func TestPayloadMobile(t *testing.T) {
	p, err := Payload("081-234-5678", 150000)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"000201", "010212", "A000000677010111", "01130066812345678", "5303764", "54071500.00", "5802TH"} {
		if !strings.Contains(p, want) {
			t.Errorf("payload %q misses %q", p, want)
		}
	}
	body, crc := p[:len(p)-4], p[len(p)-4:]
	if crc != fmt.Sprintf("%04X", CRC16([]byte(body))) || !strings.HasSuffix(body, "6304") {
		t.Errorf("bad crc in %q", p)
	}
}

func TestPayloadIDs(t *testing.T) {
	if p, err := Payload("1234567890123", 100); err != nil || !strings.Contains(p, "02131234567890123") {
		t.Errorf("national id: %q %v", p, err)
	}
	if p, err := Payload("+66812345678", 5); err != nil || !strings.Contains(p, "0066812345678") || !strings.Contains(p, "54040.05") {
		t.Errorf("+66: %q %v", p, err)
	}
	if _, err := Payload("12345", 100); err == nil {
		t.Error("bad id accepted")
	}
	if _, err := Payload("0812345678", 0); err == nil {
		t.Error("zero amount accepted")
	}
}
