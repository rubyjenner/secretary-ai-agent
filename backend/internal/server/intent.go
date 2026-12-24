package server

import (
	"context"
	"sort"
	"strings"

	"secretary-ai-agent/backend/internal/linebot"
	"secretary-ai-agent/backend/internal/qamatch"
)

// Understanding ordinary wording in the secretary OA, without any outside service.
//
// Order of handling for a member's message (see secretaryReply / answerQuestion):
//  1. exact menu words and commands (Training, เมนู, เชิญสมาชิก ...)
//  2. the team's own Q&A (the team owner's answers always win)
//  3. this file: greetings, thanks, and ordinary phrasing that asks for a menu
//     ("มีคอร์สอะไรบ้าง", "ดูโปรโมชั่น", "แคมเปนมีอะไรบ้าง") with 1-letter typo tolerance
//  4. optional AI router (airouter.go, off unless configured): only PICKS a stored answer or menu
//  5. otherwise: apologise, keep the question for the team owner (qa_unanswered) and show buttons
//
// Wording is a draft: to be reviewed with the partner.

const (
	msgSecGreeting = "สวัสดีค่ะ เลขา AI ยินดีช่วยค่ะ ถามเรื่องของทีม หรือกดปุ่มด้านล่างเพื่อดูแคมเปญ การอบรม เอกสาร ใบสมัคร และนัดหมายได้เลยนะคะ"
	msgSecThanks   = "ยินดีค่ะ ถ้ามีอะไรให้ช่วยอีก ถามได้เลยนะคะ"
	msgSecAskWhich = "ไม่แน่ใจว่าหมายถึงเมนูไหนค่ะ กดปุ่มด้านล่างหรือพิมพ์ชื่อเมนูที่ต้องการได้เลย:"
)

type intent int

const (
	intentNone intent = iota
	intentGreeting
	intentThanks
	intentMenu
	intentCampaign
	intentTraining
	intentDocuments
	intentApplication
	intentAppointment
	intentAmbiguous
)

type intentRule struct {
	id       intent
	name     string // the word the bot understands exactly (also shown when asking which one)
	keywords []string
}

// Keywords are written without spaces and in lower case (messages are normalised the same way).
var contentRules = []intentRule{
	{intentCampaign, "Sales Campaign", []string{"salescampaign", "campaign", "แคมเปญ", "โปรโมชั่น", "โปรโมชัน", "โปรโมท", "ส่วนลด", "ข้อเสนอพิเศษ", "ราคาพิเศษ", "โปรประจำเดือน", "ดีลพิเศษ"}},
	{intentTraining, "Training", []string{"training", "อบรม", "เทรนนิ่ง", "เทรน", "คอร์ส", "course", "หลักสูตร", "ตารางสอน", "ตารางเรียน", "สัมมนา", "workshop", "เวิร์กช็อป"}},
	{intentDocuments, "Documents", []string{"documents", "document", "เอกสาร", "ไฟล์", "คู่มือ", "ดาวน์โหลด", "download", "แบบฟอร์ม", "ฟอร์ม", "pdf"}},
	{intentApplication, "Application", []string{"application", "ใบสมัคร", "สมัครสอบ", "สมัครเรียน", "สมัครโครงการ", "ติดตามสถานะ", "สถานะการสมัคร", "ผลการสมัคร", "สมัคร"}},
	{intentAppointment, "Appointment", []string{"appointment", "นัดหมาย", "จองนัด", "จองคิว", "จองเวลา", "ปฏิทิน", "ตารางนัด", "นัด"}},
}

var (
	menuKeywords = []string{"เมนู", "menu", "help", "ช่วยเหลือ", "ทำอะไรได้", "ช่วยอะไรได้", "ใช้ยังไง", "ใช้งานยังไง", "เริ่มต้นยังไง", "คำสั่ง",
		// spoken short forms: "ทำไรได้บ้างอะ", "ช่วยไรได้", "ใช้ไงอะ"
		"ทำไรได้", "ช่วยไรได้", "ใช้ไง", "ใช้งานไง"}
	// Too vague to trust in a long sentence ("ที่ออฟฟิศมีอะไรบ้าง" is a team question), so only for short messages.
	vagueMenuKeywords = []string{"มีอะไรบ้าง", "มีไรบ้าง"}
	greetingKeywords  = []string{"สวัสดี", "หวัดดี", "ดีจ้า", "ดีค่ะ", "ดีครับ", "hello", "อรุณสวัสดิ์"}
	thanksKeywords    = []string{"ขอบคุณ", "ขอบใจ", "thanks", "thankyou", "thx"}
	// A long message that asks "how do I ..." / "how many days ..." is a question about the team's own
	// rules, not a request to open a menu: leave it for Q&A instead of showing a list.
	proceduralMarks = []string{"ต้องทำยังไง", "ทำยังไง", "ทำอย่างไร", "อย่างไร", "ต้องแจ้ง", "แจ้งใคร", "ขั้นตอน", "กี่วัน", "ได้ไหม", "ได้มั้ย", "เท่าไหร่", "เท่าไร", "ต้องใช้อะไร"}
	trailingPolite  = []string{"นะคะ", "นะครับ", "ค่ะ", "คะ", "ครับ", "จ้า", "จ้ะ", "หน่อยนะ", "หน่อย", "ด้วย", "นะ", "อะ", "อ่ะ", "น้า", "เนอะ"}
)

// normalizeFree lower-cases, drops spaces and punctuation and trims polite endings (ค่ะ, ครับ, หน่อย ...).
func normalizeFree(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch r {
		case ' ', '\t', '\n', '\r', '?', '？', '!', '！', '.', ',', '，', '"', '\'', '“', '”', '(', ')', '-', '_', '~', '…', '•', '*':
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	for changed := true; changed; {
		changed = false
		for _, p := range trailingPolite {
			if len([]rune(out)) > len([]rune(p))+1 && strings.HasSuffix(out, p) {
				out = strings.TrimSuffix(out, p)
				changed = true
			}
		}
	}
	return out
}

// levWithin1 reports whether a and b differ by at most one inserted, deleted or changed letter.
func levWithin1(a, b []rune) bool {
	if d := len(a) - len(b); d > 1 || d < -1 {
		return false
	}
	i, j, edits := 0, 0, 0
	for i < len(a) && j < len(b) {
		if a[i] == b[j] {
			i++
			j++
			continue
		}
		edits++
		if edits > 1 {
			return false
		}
		switch {
		case len(a) > len(b):
			i++
		case len(a) < len(b):
			j++
		default:
			i++
			j++
		}
	}
	edits += (len(a) - i) + (len(b) - j)
	return edits <= 1
}

// fuzzyContains: kw (5+ letters) appears in text allowing one typo.
func fuzzyContains(text, kw string) bool {
	t, k := []rune(text), []rune(kw)
	if len(k) < 5 {
		return false
	}
	for size := len(k) - 1; size <= len(k)+1; size++ {
		for start := 0; start+size <= len(t); start++ {
			if levWithin1(t[start:start+size], k) {
				return true
			}
		}
	}
	return false
}

// bestKeyword returns how strongly text matches the keywords: the length of the longest exact keyword,
// or one less for a typo-tolerant match. 0 = no match.
func bestKeyword(text string, keywords []string) int {
	best := 0
	for _, kw := range keywords {
		n := len([]rune(kw))
		switch {
		case strings.Contains(text, kw):
			if n > best {
				best = n
			}
		case fuzzyContains(text, kw):
			if n-1 > best {
				best = n - 1
			}
		}
	}
	return best
}

type scoredRule struct {
	rule  intentRule
	score int
}

func containsAny(text string, list []string) bool {
	for _, x := range list {
		if strings.Contains(text, x) {
			return true
		}
	}
	return false
}

// detectIntent works out what an ordinary sentence is asking for. For intentAmbiguous the second
// result lists the menu names it could be (the bot then asks which one).
func detectIntent(text string) (intent, []string) {
	norm := normalizeFree(text)
	n := len([]rune(norm))
	if norm == "" {
		return intentNone, nil
	}

	var hits []scoredRule
	for _, r := range contentRules {
		if sc := bestKeyword(norm, r.keywords); sc > 0 {
			hits = append(hits, scoredRule{r, sc})
		}
	}

	if len(hits) == 0 {
		switch {
		case n <= 20 && containsAny(norm, thanksKeywords):
			return intentThanks, nil
		case n <= 16 && (containsAny(norm, greetingKeywords) || norm == "hi" || norm == "hey"):
			return intentGreeting, nil
		case containsAny(norm, menuKeywords):
			return intentMenu, nil
		case n <= 12 && containsAny(norm, vagueMenuKeywords):
			return intentMenu, nil
		}
		return intentNone, nil
	}

	if n > 12 && containsAny(norm, proceduralMarks) {
		return intentNone, nil // a question about the team's own rules: Q&A or the owner decides
	}

	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	top := hits[0]
	var near []string
	for _, h := range hits {
		if top.score-h.score <= 3 { // close scores: the sentence could mean either menu
			near = append(near, h.rule.name)
		}
	}
	if len(near) > 1 {
		return intentAmbiguous, near
	}
	return top.rule.id, nil
}

// intentReply runs the menu behind an intent. nil = not a menu intent.
func (s *Server) intentReply(ctx context.Context, clientID, userID string, in intent) []string {
	switch in {
	case intentGreeting:
		return []string{msgSecGreeting}
	case intentThanks:
		return []string{msgSecThanks}
	case intentMenu:
		return []string{msgSecMenu}
	case intentCampaign:
		return s.campaignsReply(ctx, clientID)
	case intentTraining:
		return s.trainingReply(ctx, clientID)
	case intentDocuments:
		return s.documentsReply(ctx, clientID)
	case intentApplication:
		return s.applicationsReply(ctx, clientID, userID)
	case intentAppointment:
		return s.appointmentsReply(ctx, clientID, userID)
	}
	return nil
}

// routeFreeText is called when the team's Q&A had no answer.
func (s *Server) routeFreeText(ctx context.Context, clientID, userID, text string, items []qamatch.Item) []string {
	in, names := detectIntent(text)
	switch in {
	case intentNone:
		// fall through to the optional AI router
	case intentAmbiguous:
		return []string{msgSecAskWhich + "\n• " + strings.Join(names, "\n• ")}
	default:
		return s.intentReply(ctx, clientID, userID, in)
	}
	if choice := s.aiRoute(ctx, userID, text, items); choice != "" {
		return s.applyAIChoice(ctx, clientID, userID, choice, items)
	}
	return nil
}

// ---- LINE buttons under the secretary's replies ----

// secQuick is a single "เมนู" button. The six menu buttons live in the OA's Rich menu
// (see richmenu.go); the text menu stays one tap away for people whose app does not show it.
var secQuick = []linebot.QuickReply{
	{Label: "เมนู", Text: "เมนู"},
}

// secretaryMessages wraps secretaryReply and adds the menu buttons under replies that leave the
// person with nothing to tap (menu, greeting, "no answer", "which one").
func (s *Server) secretaryMessages(ctx context.Context, clientID, userID, text string) []linebot.Message {
	return s.withButtons(ctx, clientID, userID, s.secretaryReply(ctx, clientID, userID, text))
}

// secOwnerQuick adds the two admin shortcuts, so an owner never has to remember the words.
var secOwnerQuick = []linebot.QuickReply{
	{Label: "เมนู", Text: "เมนู"},
	{Label: "เข้าเว็บ", Text: "เข้าเว็บ"},
	{Label: "เชิญสมาชิก", Text: "เชิญสมาชิก"},
}

// secCoAdminQuick: a co-admin may open the web page but cannot invite members.
var secCoAdminQuick = []linebot.QuickReply{
	{Label: "เมนู", Text: "เมนู"},
	{Label: "เข้าเว็บ", Text: "เข้าเว็บ"},
}

// withButtons turns reply texts into messages, with quick-reply buttons under the last one when it
// leaves the person with nothing to tap. Owners also get the admin shortcuts.
func (s *Server) withButtons(ctx context.Context, clientID, userID string, texts []string) []linebot.Message {
	if len(texts) == 0 {
		return nil
	}
	quick := secQuick
	if last := texts[len(texts)-1]; wantsButtons(last) {
		var isOwner, isCoAdmin bool
		if err := s.db.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM clients WHERE id = $1 AND owner_line_user_id = $2),
			        EXISTS (SELECT 1 FROM members WHERE client_id = $1 AND line_user_id = $2 AND status = 'active' AND is_admin)`,
			clientID, userID).Scan(&isOwner, &isCoAdmin); err == nil {
			switch {
			case isOwner:
				quick = secOwnerQuick
			case isCoAdmin:
				quick = secCoAdminQuick
			}
		}
	}
	msgs := make([]linebot.Message, 0, len(texts))
	for i, t := range texts {
		if i == len(texts)-1 && wantsButtons(t) {
			msgs = append(msgs, linebot.TextQuick(t, quick...))
		} else {
			msgs = append(msgs, linebot.Text(t))
		}
	}
	return msgs
}

func wantsButtons(t string) bool {
	for _, p := range []string{msgSecMenu, msgSecNoAnswer, msgSecGreeting, msgSecThanks, msgSecAskWhich, msgSecWelcomeMember, msgSecWelcomeOwner, msgSecWelcomeCoAdmin} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}
