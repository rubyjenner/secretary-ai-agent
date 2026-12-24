package server

import (
	"regexp"
	"strconv"
	"strings"
)

// Understanding ordinary wording in the storefront OA (LINE OA #1), without any outside service.
// A visitor does not know the exact menu words, so besides the six menu buttons the bot accepts
// everyday phrasing ("ราคาเท่าไหร่", "อยากสมัคร", "เลือก starter", "โอนแล้วค่ะ", "ถึงไหนแล้ว") with
// 1-letter typo tolerance (helpers from intent.go).
//
// Order of handling is in storefrontMessages (chatsignup.go): sign-up form in progress ->
// exact menu words -> this file -> existing keyword switch -> friendly fallback with buttons.
//
// Wording and keyword lists are a draft: to be extended from real conversations.

type storeIntent int

const (
	storeNone storeIntent = iota
	storeGreeting
	storeThanks
	storeMenu
	storeInfo
	storePackages
	storeSignup
	storePayment
	storePaidClaim
	storeStatus
	storeContact
	storeDecline
	storeWait
)

var (
	storePaidWords    = []string{"โอนแล้ว", "โอนเงินแล้ว", "จ่ายแล้ว", "จ่ายเงินแล้ว", "ชำระแล้ว", "ชำระเงินแล้ว", "โอนไปแล้ว", "จ่ายไปแล้ว", "โอนเรียบร้อย", "ชำระเรียบร้อย", "ส่งเงินแล้ว"}
	storeWaitWords    = []string{"ต้องรอ", "รอด้วย", "รอนาน", "รอกี่", "ใช้เวลากี่", "นานไหม", "นานมั้ย", "กี่วัน", "กี่ชั่วโมง", "เมื่อไหร่ได้", "เมื่อไรได้", "ได้เมื่อไหร่", "ได้เมื่อไร", "เสร็จเมื่อไหร่", "เสร็จเมื่อไร", "ต้องใช้เวลา"}
	storeStatusWords  = []string{"สถานะ", "ถึงไหนแล้ว", "ถึงไหน", "คืบหน้า", "เสร็จยัง", "เสร็จหรือยัง", "ใช้ได้หรือยัง", "ใช้ได้ยัง", "พร้อมใช้งานหรือยัง", "พร้อมยัง", "คำขอของฉัน", "คำขอของผม", "คำขอของหนู", "บริการของฉัน", "เช็คสถานะ", "ตรวจสอบคำขอ", "ตามเรื่อง", "ได้รับเรื่องไหม", "ได้รับเรื่องมั้ย"}
	storePaymentWords = []string{"ชำระเงิน", "จ่ายเงิน", "โอนเงิน", "ชำระ", "จ่ายยังไง", "จ่ายไง", "คิวอาร์", "พร้อมเพย์", "promptpay", "qr", "เลขบัญชี", "สลิป", "จ่ายตังค์", "ขอบัญชี", "บัญชีธนาคาร"}
	storeContactWords = []string{"ติดต่อ", "ทีมงาน", "แอดมิน", "admin", "เจ้าหน้าที่", "คุยกับคน", "คุยกับทีม", "ขอคุยกับ", "เบอร์โทร", "โทรหา", "ร้องเรียน", "แจ้งปัญหา", "มีปัญหา", "ช่วยด้วย", "สอบถามเพิ่ม", "พนักงาน", "ฝากข้อความ", "ฝากเรื่อง"}
	storeDeclineWords = []string{"ไม่สมัคร", "ไม่เอา", "ไม่สนใจ", "ไม่ต้องการ", "ยังไม่เอา", "ยังไม่สนใจ", "ไว้ก่อน", "คิดดูก่อน", "ขอคิดดู", "ปรึกษาก่อน", "ขอปรึกษา"}
	storeHowWords     = []string{"ยังไง", "อย่างไร", "ขั้นตอน", "ทำไง", "คืออะไร", "ทำอะไรได้", "ทำไรได้", "ใช้ไง", "ช่วยอะไรได้", "ช่วยไรได้", "ทำงานยังไง"}
	storeSignupWords  = []string{"ขอใช้บริการ", "ขอใช้", "สมัคร", "ลงทะเบียน", "อยากใช้", "อยากได้", "ต้องการใช้", "ต้องการสมัคร", "เริ่มใช้", "เริ่มต้นใช้", "ขอสมัคร", "register", "signup", "ใช้บริการ", "เปิดบริการ", "ซื้อ", "สั่งซื้อ", "ลองใช้", "ทดลองใช้", "เอาเลย", "ขอเลขา", "อยากมีเลขา"}
	storePackageWords = []string{"แพ็กเกจ", "แพคเกจ", "แพ็คเกจ", "แพ็คเก็จ", "แพ็กเก็จ", "แพคเก็จ", "package", "packages", "ราคา", "ค่าบริการ", "ค่าใช้จ่าย", "เท่าไหร่", "เท่าไร", "กี่บาท", "price", "pricing", "plan", "รายเดือน", "รายปี", "ถูกสุด", "แพงสุด"}
	storeInfoWords    = []string{"ข้อมูลบริการ", "รายละเอียด", "เลขาai", "เลขา", "บริการอะไร", "ทำอะไรได้", "ทำไรได้", "คืออะไร", "ใช้ทำอะไร", "ฟีเจอร์", "feature", "สนใจ", "อยากรู้", "สอบถาม", "ขั้นตอน", "ใช้ยังไง", "ใช้งานยังไง", "ใช้ไง", "ช่วยอะไรได้", "ช่วยไรได้", "ข้อมูล"}
	storeMenuWords    = []string{"เมนู", "menu", "help", "ช่วยเหลือ", "เริ่มต้น", "ตัวเลือก"}
	// words that mean "tell me about the packages / prices" even when a package name is in the sentence
	storePriceWords    = []string{"ราคา", "เท่าไหร่", "เท่าไร", "กี่บาท", "ค่าบริการ", "ค่าใช้จ่าย", "ต่างกัน", "เปรียบเทียบ", "รายละเอียด", "ได้กี่คน", "กี่คน", "มีอะไรบ้าง", "price", "สิทธิ์", "รวมอะไร", "แตกต่าง"}
	storeGreetingWords = []string{"สวัสดี", "หวัดดี", "ดีจ้า", "ดีค่ะ", "ดีครับ", "hello", "อรุณสวัสดิ์"}
	storeThanksWords   = []string{"ขอบคุณ", "ขอบใจ", "thanks", "thankyou", "thx"}
	storeCancelWords   = map[string]bool{"ยกเลิก": true, "เลิก": true, "ไม่เอาแล้ว": true, "ไม่สมัครแล้ว": true, "cancel": true, "ไม่ทำแล้ว": true, "เลิกทำ": true, "ไม่ขอแล้ว": true}
	storeConsentWords  = map[string]bool{"ยินยอม": true, "ยอมรับ": true, "ตกลง": true, "ok": true, "okay": true, "โอเค": true, "ได้": true, "ได้เลย": true, "ยืนยัน": true, "ใช่": true, "yes": true, "y": true, "เห็นด้วย": true, "ยินดี": true, "เอาเลย": true, "ส่งเลย": true, "ถูกต้อง": true, "agree": true, "ยอม": true}
)

// findPackageMention reports which package name the sentence contains (exact or one typo).
// n is how many different packages it names; idx is only meaningful when n == 1.
func findPackageMention(norm string, names []string) (idx, n int) {
	idx = -1
	for i, name := range names {
		nn := normalizeFree(name)
		if nn == "" {
			continue
		}
		if strings.Contains(norm, nn) || fuzzyContains(norm, nn) {
			idx = i
			n++
		}
	}
	return idx, n
}

// detectStoreIntent works out what an ordinary sentence to the storefront asks for.
// pkg is the index of the package the sentence names (>= 0 only for storeSignup).
func detectStoreIntent(text string, pkgNames []string) (in storeIntent, pkg int) {
	norm := normalizeFree(text)
	n := len([]rune(norm))
	if norm == "" {
		return storeNone, -1
	}
	// normalizeFree also trims endings such as "นะ", which would cut "สถานะ" to "สถา": try the
	// untrimmed text too.
	loose := normalizeLoose(text)
	hit := func(words []string) bool { return bestKeyword(norm, words) > 0 || bestKeyword(loose, words) > 0 }

	switch {
	case hit(storePaidWords):
		return storePaidClaim, -1
	case hit(storeWaitWords):
		return storeWait, -1
	case hit(storeStatusWords):
		return storeStatus, -1
	case hit(storePaymentWords):
		return storePayment, -1
	case hit(storeContactWords):
		return storeContact, -1
	case hit(storeDeclineWords):
		return storeDecline, -1
	}

	idx, named := findPackageMention(norm, pkgNames)
	pricey := hit(storePriceWords)
	switch {
	case named > 1:
		return storePackages, -1 // "Starter กับ Team ต่างกันยังไง"
	case named == 1 && pricey:
		return storePackages, -1 // "Team ราคาเท่าไหร่"
	case named == 1:
		return storeSignup, idx // "เลือก starter", "สนใจ team", "Starter"
	}

	hasPkg := hit(storePackageWords)
	switch {
	case hasPkg:
		return storePackages, -1
	case hit(storeHowWords) && (hit(storeSignupWords) || hit(storeInfoWords)):
		return storeInfo, -1 // "สมัครยังไง", "ขั้นตอนเป็นยังไง": explain the steps first
	case hit(storeSignupWords):
		return storeSignup, -1
	case hit(storeInfoWords):
		return storeInfo, -1
	case hit(storeMenuWords) && n <= 12:
		return storeMenu, -1
	case n <= 20 && hit(storeThanksWords):
		return storeThanks, -1
	case n <= 16 && (hit(storeGreetingWords) || norm == "hi" || norm == "hey"):
		return storeGreeting, -1
	}
	return storeNone, -1
}

var (
	digitRe = regexp.MustCompile(`[0-9]+`)
	// a pasted email inside a sentence ("อีเมลคือ a@b.com ค่ะ")
	emailFindRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

// normalizeLoose lower-cases and drops spaces and punctuation, but keeps polite endings.
func normalizeLoose(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch r {
		case ' ', '\t', '\n', '\r', '?', '？', '!', '！', '.', ',', '，', '"', '\'', '“', '”', '(', ')', '-', '_', '~', '…', '•', '*':
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isCancel(text string) bool { return storeCancelWords[normalizeFree(text)] }

func isConsent(text string) bool { return storeConsentWords[normalizeFree(text)] }

func extractEmail(text string) string { return emailFindRe.FindString(text) }

// oneNumber returns the only number in a short answer ("10 คน", "ประมาณ 20", "เลือกข้อ 2").
func oneNumber(text string) (int, bool) {
	t := strings.TrimSpace(text)
	if len([]rune(t)) > 25 {
		return 0, false
	}
	all := digitRe.FindAllString(t, -1)
	if len(all) != 1 {
		return 0, false
	}
	n, err := strconv.Atoi(all[0])
	return n, err == nil
}

// stripLead removes lead-in words from a free-text answer ("ชื่อทีม ABC" -> "ABC").
func stripLead(text string) string {
	v := strings.TrimSpace(text)
	leads := []string{"ชื่อทีมคือ", "ชื่อธุรกิจคือ", "ชื่อบริษัทคือ", "ชื่อทีม", "ชื่อธุรกิจ", "ชื่อบริษัท", "ทีมชื่อ", "ผมชื่อ", "ฉันชื่อ", "ดิฉันชื่อ", "หนูชื่อ", "เราชื่อ", "ชื่อคือ", "ชื่อว่า", "ชื่อ", "คือ"}
	for _, p := range leads {
		if v == p {
			return v // the answer is just the lead-in word
		}
	}
	for _, p := range leads {
		if strings.HasPrefix(v, p) {
			rest := strings.TrimLeft(strings.TrimPrefix(v, p), " :：-")
			if strings.TrimSpace(rest) != "" {
				return strings.TrimSpace(rest)
			}
		}
	}
	return v
}
