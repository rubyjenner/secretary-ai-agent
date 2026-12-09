// Package promptpay builds a Thai PromptPay QR payload (EMVCo "Thai QR Payment", credit transfer).
// The payload is the text to turn into a QR code; scanning it in any Thai banking app opens a
// transfer to the given PromptPay ID with the amount filled in.
package promptpay

import (
	"errors"
	"fmt"
	"strings"
)

// CRC16 is CRC-16/CCITT-FALSE (poly 0x1021, init 0xFFFF) as required by EMVCo QR.
func CRC16(data []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func field(tag, value string) string { return fmt.Sprintf("%s%02d%s", tag, len(value), value) }

// Payload returns the QR text for paying amountSatang to a PromptPay ID: a mobile number
// (0812345678 or +66812345678), a 13-digit national ID / tax ID, or a 15-digit e-wallet ID.
func Payload(id string, amountSatang int64) (string, error) {
	if amountSatang <= 0 {
		return "", errors.New("promptpay: amount must be positive")
	}
	var digits strings.Builder
	for _, r := range id {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	d := digits.String()

	var sub string
	switch {
	case len(d) == 10 && d[0] == '0': // mobile 0XXXXXXXXX -> 0066XXXXXXXXX
		sub = field("01", "0066"+d[1:])
	case len(d) == 11 && strings.HasPrefix(d, "66"): // +66XXXXXXXXX
		sub = field("01", "00"+d)
	case len(d) == 13:
		sub = field("02", d)
	case len(d) == 15:
		sub = field("03", d)
	default:
		return "", errors.New("promptpay: ID must be a mobile number, 13-digit ID or 15-digit e-wallet ID")
	}

	p := field("00", "01") +
		field("01", "12") + // 12 = dynamic QR (one-time, with amount)
		field("29", field("00", "A000000677010111")+sub) +
		field("53", "764") + // THB
		field("54", fmt.Sprintf("%d.%02d", amountSatang/100, amountSatang%100)) +
		field("58", "TH") +
		"6304"
	return fmt.Sprintf("%s%04X", p, CRC16([]byte(p))), nil
}
