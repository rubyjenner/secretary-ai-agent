package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"secretary-ai-agent/backend/internal/linebot"
)

// Sign-up inside the LINE chat (storefront OA #1). The customer answers one question at a time,
// receives the PromptPay QR as a picture and sends the slip as a picture. The web form still works
// as the backup. Answers are kept in signup_sessions only while the customer is filling them in.
//
//   ขอใช้บริการ -> เลือกแพ็กเกจ -> ชื่อทีม -> ชื่อผู้ขอ -> อีเมล -> จำนวนสมาชิก -> ยินยอม -> QR -> ส่งสลิป

// Draft wording: to be reviewed with the partner.
const (
	msgSignupIntro     = "ขอใช้บริการเลขา AI ในแชตนี้ได้เลยค่ะ ตอบทีละข้อ ใช้เวลาไม่กี่นาที (พิมพ์ ยกเลิก ได้ทุกเมื่อ)\n\nเลือกแพ็กเกจ พิมพ์หมายเลขหรือกดปุ่มด้านล่าง:\n"
	msgSignupExisting  = "คุณมีคำขอ \"%s\" ที่ยังรอชำระเงินอยู่ค่ะ พิมพ์ ชำระเงิน เพื่อรับ QR หรือพิมพ์ เริ่มคำขอใหม่ เพื่อทำคำขอใหม่"
	msgSignupBadPkg    = "ไม่พบแพ็กเกจนั้นค่ะ พิมพ์หมายเลข 1-%d หรือชื่อแพ็กเกจ"
	msgSignupAskName   = "เลือกแพ็กเกจ %s แล้วค่ะ\nชื่อทีมหรือธุรกิจของคุณคืออะไรคะ"
	msgSignupAskOwner  = "ชื่อ-นามสกุลของผู้ขอใช้บริการคะ"
	msgSignupAskEmail  = "อีเมลสำหรับติดต่อคะ"
	msgSignupBadEmail  = "อีเมลดูไม่ถูกต้องค่ะ ลองพิมพ์ใหม่ เช่น name@example.com"
	msgSignupAskCount  = "ทีมของคุณมีสมาชิกประมาณกี่คนคะ (พิมพ์เป็นตัวเลข)"
	msgSignupBadCount  = "พิมพ์เป็นตัวเลข 1-10000 ค่ะ เช่น 10"
	msgSignupBadText   = "พิมพ์ข้อความไม่เกิน 100 ตัวอักษรค่ะ"
	msgSignupConsent   = "สรุปคำขอ\n• แพ็กเกจ: %s\n• ทีม: %s\n• ผู้ขอ: %s (%s)\n• สมาชิกโดยประมาณ: %d คน\n\nยินยอมให้เก็บและใช้ข้อมูลนี้ตามนโยบายความเป็นส่วนตัว (PDPA) เพื่อให้บริการหรือไม่คะ (ข้อความร่าง รอฝ่ายที่ดูแลยืนยัน)"
	msgSignupAskAgain  = "กดปุ่ม ยินยอม เพื่อส่งคำขอ หรือพิมพ์ ยกเลิก ค่ะ"
	msgSignupCancelled = "ยกเลิกการขอใช้บริการแล้วค่ะ พิมพ์ ขอใช้บริการ เมื่อพร้อมเริ่มใหม่ได้เลย"
	msgSignupPkgGone   = "ขออภัยค่ะ แพ็กเกจนี้ปิดให้บริการแล้ว พิมพ์ ขอใช้บริการ เพื่อเริ่มใหม่"
	msgSignupDone      = "รับคำขอของ \"%s\" แล้วค่ะ รหัสคำขอ %s (ผูกกับ LINE นี้แล้ว ไม่ต้องจดก็ได้)"
	msgPayPreparing    = "ยอดชำระ %.0f บาท ช่องทางชำระเงินกำลังเตรียมค่ะ ทีมงานจะแจ้งในแชตนี้เมื่อพร้อม"
	msgSlipHint        = "โอนเสร็จแล้วส่งรูปสลิปมาในแชตนี้ได้เลยค่ะ ทีมงานจะตรวจยอดทีหลัง คุณไม่ต้องรอ ขั้นตอนต่อไปเริ่มได้ทันที"
	msgNoSlipTarget    = "ยังไม่พบคำขอที่รอชำระเงินค่ะ พิมพ์ ขอใช้บริการ เพื่อเริ่มต้น"
	msgSlipTooLarge    = "รูปใหญ่เกินไปค่ะ (เกิน 3 MB) ลองส่งรูปใหม่ที่เล็กลง"
	msgSlipBadType     = "ส่งเป็นรูปภาพ JPEG หรือ PNG เท่านั้นค่ะ"
	msgSlipTooMany     = "ส่งสลิปมาหลายใบแล้วค่ะ รอทีมงานตรวจก่อนนะคะ"
)

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

type signupPackage struct {
	ID    string
	Name  string
	Desc  string
	Price int64
	Max   *int
}

type signupState struct {
	Step       string
	PackageID  *string
	Name       string
	OwnerName  string
	OwnerEmail string
	Members    int
}

func textMessages(texts ...string) []linebot.Message {
	out := make([]linebot.Message, 0, len(texts))
	for _, t := range texts {
		out = append(out, linebot.Text(t))
	}
	return out
}

// storefrontMessages answers one text message sent to the storefront OA. Sign-up and payment are
// handled here (they need pictures and buttons); everything else goes to storefrontReply.
func (s *Server) storefrontMessages(ctx context.Context, userID, text string) []linebot.Message {
	if st := s.signupLoad(ctx, userID); st != nil {
		switch {
		case isCancel(text):
			s.signupClear(ctx, userID)
			return textMessages(msgSignupCancelled)
		case text == "ขอใช้บริการ" || text == "เริ่มคำขอใหม่":
			// restarts below
		case exactMenus[text]:
			s.signupClear(ctx, userID) // another menu button: leave the form
		default:
			return s.signupStep(ctx, userID, st, text)
		}
	}
	switch text {
	case "ขอใช้บริการ":
		s.clearMode(ctx, userID)
		return s.signupStart(ctx, userID, false, -1)
	case "เริ่มคำขอใหม่":
		s.clearMode(ctx, userID)
		return s.signupStart(ctx, userID, true, -1)
	case "ชำระเงิน":
		s.clearMode(ctx, userID)
		return s.paymentMessages(ctx, userID)
	}
	// Ordinary wording ("ราคาเท่าไหร่", "อยากสมัคร", "โอนแล้วค่ะ"). While a case with the team is open or
	// contact mode is on, free text belongs to that conversation (storefrontReply handles it).
	if !exactMenus[text] && !codeRe.MatchString(strings.ToUpper(text)) {
		if _, open := s.openCase(ctx, userID); !open && !s.inContactMode(ctx, userID) {
			if msgs := s.storeIntentMessages(ctx, userID, text); msgs != nil {
				return msgs
			}
		}
	}
	replies := s.storefrontReply(ctx, userID, text)
	if len(replies) == 1 && replies[0] == msgFallback {
		return []linebot.Message{linebot.TextQuick(msgFallback, storeQuick...)}
	}
	return textMessages(replies...)
}

var storeQuick = []linebot.QuickReply{
	{Label: "ข้อมูลบริการ", Text: "ข้อมูลบริการ"},
	{Label: "แพ็กเกจและราคา", Text: "แพ็กเกจและค่าบริการ"},
	{Label: "ขอใช้บริการ", Text: "ขอใช้บริการ"},
	{Label: "ชำระเงิน", Text: "ชำระเงิน"},
	{Label: "สถานะของฉัน", Text: "สถานะและบริการของฉัน"},
	{Label: "ติดต่อทีมงาน", Text: "ติดต่อทีมงาน"},
}

const (
	msgStoreThanks  = "ยินดีค่ะ ถ้ามีอะไรให้ช่วยอีก ถามได้เลยนะคะ"
	msgStoreWait    = "หลังชำระเงินและส่งสลิป คุณไม่ต้องรอหน้าจอค่ะ ทีมงานจะตรวจยอดและตั้งค่า LINE OA เลขาให้เป็นของทีมคุณ เสร็จแล้วจะแจ้งในแชตนี้ทันที"
	msgStoreDecline = "ได้ค่ะ ไม่เป็นไรเลย ถ้าสนใจภายหลังพิมพ์ ขอใช้บริการ ได้ทุกเมื่อ หรือกด ติดต่อทีมงาน ถ้ามีคำถามค่ะ"
)

// storeIntentMessages answers everyday wording (see storeintent.go). nil = not understood.
func (s *Server) storeIntentMessages(ctx context.Context, userID, text string) []linebot.Message {
	var names []string
	pkgs, err := s.signupPackages(ctx)
	if err != nil {
		log.Printf("store intent packages: %v", err)
	}
	for _, p := range pkgs {
		names = append(names, p.Name)
	}
	in, pick := detectStoreIntent(text, names)
	switch in {
	case storeGreeting, storeMenu:
		return []linebot.Message{linebot.TextQuick(msgGreeting, storeQuick...)}
	case storeThanks:
		return []linebot.Message{linebot.TextQuick(msgStoreThanks, storeQuick...)}
	case storeDecline:
		return []linebot.Message{linebot.TextQuick(msgStoreDecline, storeQuick...)}
	case storeInfo:
		return []linebot.Message{linebot.TextQuick(msgInfo,
			linebot.QuickReply{Label: "ขอใช้บริการ", Text: "ขอใช้บริการ"},
			linebot.QuickReply{Label: "แพ็กเกจและราคา", Text: "แพ็กเกจและค่าบริการ"},
			linebot.QuickReply{Label: "ติดต่อทีมงาน", Text: "ติดต่อทีมงาน"})}
	case storePackages:
		return []linebot.Message{linebot.TextQuick(strings.Join(s.packagesText(ctx), "\n"),
			linebot.QuickReply{Label: "ขอใช้บริการ", Text: "ขอใช้บริการ"},
			linebot.QuickReply{Label: "ติดต่อทีมงาน", Text: "ติดต่อทีมงาน"})}
	case storeSignup:
		s.clearMode(ctx, userID)
		return s.signupStart(ctx, userID, false, pick)
	case storePayment:
		s.clearMode(ctx, userID)
		return s.paymentMessages(ctx, userID)
	case storePaidClaim:
		s.clearMode(ctx, userID)
		return textMessages(s.paymentClaimed(ctx, userID)...)
	case storeWait:
		out := textMessages(msgStoreWait)
		if st := s.statusText(ctx, userID); len(st) > 0 && st[0] != msgNoReq {
			out = append(out, textMessages(st...)...)
		}
		return out
	case storeStatus:
		s.clearMode(ctx, userID)
		return textMessages(s.statusText(ctx, userID)...)
	case storeContact:
		return textMessages(s.startContact(ctx, userID)...)
	}
	return nil
}

func (s *Server) signupLoad(ctx context.Context, userID string) *signupState {
	var st signupState
	err := s.db.QueryRow(ctx,
		`SELECT step, package_id::text, name, owner_name, owner_email, expected_members
		   FROM signup_sessions
		  WHERE line_user_id = $1 AND updated_at > now() - interval '24 hours'`,
		userID).Scan(&st.Step, &st.PackageID, &st.Name, &st.OwnerName, &st.OwnerEmail, &st.Members)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("signup load: %v", err)
		}
		return nil
	}
	return &st
}

func (s *Server) signupClear(ctx context.Context, userID string) {
	if _, err := s.db.Exec(ctx, `DELETE FROM signup_sessions WHERE line_user_id = $1`, userID); err != nil {
		log.Printf("signup clear: %v", err)
	}
}

func (s *Server) signupPackages(ctx context.Context) ([]signupPackage, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id::text, name, description, price_satang, max_members FROM packages WHERE active ORDER BY sort, price_satang`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []signupPackage
	for rows.Next() {
		var p signupPackage
		if err := rows.Scan(&p.ID, &p.Name, &p.Desc, &p.Price, &p.Max); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func packageQuickReplies(pkgs []signupPackage) []linebot.QuickReply {
	items := make([]linebot.QuickReply, 0, len(pkgs)+1)
	for i, p := range pkgs {
		items = append(items, linebot.QuickReply{Label: fmt.Sprintf("%d. %s", i+1, p.Name), Text: strconv.Itoa(i + 1)})
	}
	return append(items, linebot.QuickReply{Label: "ยกเลิก", Text: "ยกเลิก"})
}

// pick >= 0 is the index of a package the customer already named ("เลือก starter"): skip the list.
func (s *Server) signupStart(ctx context.Context, userID string, force bool, pick int) []linebot.Message {
	if !force {
		var name string
		err := s.db.QueryRow(ctx,
			`SELECT c.name FROM clients c
			  WHERE c.owner_line_user_id = $1 AND c.status = 'awaiting_payment'
			    AND EXISTS (SELECT 1 FROM payments p WHERE p.client_id = c.id AND p.status = 'pending')
			  ORDER BY c.created_at DESC LIMIT 1`, userID).Scan(&name)
		if err == nil {
			return []linebot.Message{linebot.TextQuick(fmt.Sprintf(msgSignupExisting, name),
				linebot.QuickReply{Label: "ชำระเงิน", Text: "ชำระเงิน"},
				linebot.QuickReply{Label: "เริ่มคำขอใหม่", Text: "เริ่มคำขอใหม่"})}
		}
	}
	pkgs, err := s.signupPackages(ctx)
	if err != nil {
		log.Printf("signup packages: %v", err)
		return textMessages(msgTryAgain)
	}
	if len(pkgs) == 0 {
		return textMessages("ยังไม่มีแพ็กเกจที่เปิดให้บริการค่ะ")
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM signup_sessions WHERE updated_at < now() - interval '24 hours'`); err != nil {
		log.Printf("signup cleanup: %v", err)
	}
	if pick >= 0 && pick < len(pkgs) {
		if _, err := s.db.Exec(ctx,
			`INSERT INTO signup_sessions (line_user_id, step, package_id) VALUES ($1, 'name', $2)
			 ON CONFLICT (line_user_id) DO UPDATE
			   SET step = 'name', package_id = $2, name = '', owner_name = '', owner_email = '',
			       expected_members = 1, updated_at = now()`, userID, pkgs[pick].ID); err != nil {
			log.Printf("signup start (picked): %v", err)
			return textMessages(msgTryAgain)
		}
		return textMessages(fmt.Sprintf(msgSignupAskName, pkgs[pick].Name))
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO signup_sessions (line_user_id, step) VALUES ($1, 'package')
		 ON CONFLICT (line_user_id) DO UPDATE
		   SET step = 'package', package_id = NULL, name = '', owner_name = '', owner_email = '',
		       expected_members = 1, updated_at = now()`, userID); err != nil {
		log.Printf("signup start: %v", err)
		return textMessages(msgTryAgain)
	}
	var b strings.Builder
	b.WriteString(msgSignupIntro)
	for i, p := range pkgs {
		fmt.Fprintf(&b, "%d. %s — %.0f บาท", i+1, p.Name, float64(p.Price)/100)
		if p.Max != nil {
			fmt.Fprintf(&b, " (สูงสุด %d คน)", *p.Max)
		}
		if p.Desc != "" {
			b.WriteString("\n   " + p.Desc)
		}
		b.WriteString("\n")
	}
	return []linebot.Message{linebot.TextQuick(strings.TrimRight(b.String(), "\n"), packageQuickReplies(pkgs)...)}
}

// signupAdvance stores one answer and moves to the next step. col is always a constant from this file.
func (s *Server) signupAdvance(ctx context.Context, userID, col string, val any, next string) bool {
	switch col {
	case "package_id", "name", "owner_name", "owner_email", "expected_members":
	default:
		return false
	}
	q := fmt.Sprintf(`UPDATE signup_sessions SET %s = $2, step = $3, updated_at = now() WHERE line_user_id = $1`, col)
	if _, err := s.db.Exec(ctx, q, userID, val, next); err != nil {
		log.Printf("signup advance: %v", err)
		return false
	}
	return true
}

func (s *Server) signupStep(ctx context.Context, userID string, st *signupState, text string) []linebot.Message {
	fail := textMessages(msgTryAgain)
	switch st.Step {
	case "package":
		pkgs, err := s.signupPackages(ctx)
		if err != nil || len(pkgs) == 0 {
			return fail
		}
		names := make([]string, len(pkgs))
		for i, p := range pkgs {
			names[i] = p.Name
		}
		i := pickPackage(text, names)
		if i < 0 {
			if in, _ := detectStoreIntent(text, names); in == storePackages || in == storeInfo {
				return []linebot.Message{linebot.Text(strings.Join(s.packagesText(ctx), "\n")),
					linebot.TextQuick("เลือกแพ็กเกจที่ต้องการ พิมพ์หมายเลขหรือชื่อ หรือกดปุ่มด้านล่างได้เลยค่ะ", packageQuickReplies(pkgs)...)}
			}
			return []linebot.Message{linebot.TextQuick(fmt.Sprintf(msgSignupBadPkg, len(pkgs)), packageQuickReplies(pkgs)...)}
		}
		if !s.signupAdvance(ctx, userID, "package_id", pkgs[i].ID, "name") {
			return fail
		}
		return textMessages(fmt.Sprintf(msgSignupAskName, pkgs[i].Name))
	case "name":
		v, ok := cleanShortText(stripLead(text))
		if !ok {
			return textMessages(msgSignupBadText)
		}
		if !s.signupAdvance(ctx, userID, "name", v, "owner_name") {
			return fail
		}
		return textMessages(msgSignupAskOwner)
	case "owner_name":
		v, ok := cleanShortText(stripLead(text))
		if !ok {
			return textMessages(msgSignupBadText)
		}
		if !s.signupAdvance(ctx, userID, "owner_name", v, "email") {
			return fail
		}
		return textMessages(msgSignupAskEmail)
	case "email":
		v := extractEmail(text)
		if v == "" || len(v) > 200 || !emailRe.MatchString(v) {
			return textMessages(msgSignupBadEmail)
		}
		if !s.signupAdvance(ctx, userID, "owner_email", v, "members") {
			return fail
		}
		return []linebot.Message{linebot.TextQuick(msgSignupAskCount,
			linebot.QuickReply{Label: "5", Text: "5"}, linebot.QuickReply{Label: "10", Text: "10"},
			linebot.QuickReply{Label: "20", Text: "20"}, linebot.QuickReply{Label: "50", Text: "50"},
			linebot.QuickReply{Label: "ยกเลิก", Text: "ยกเลิก"})}
	case "members":
		n, ok := parseMembers(text)
		if !ok {
			return textMessages(msgSignupBadCount)
		}
		if !s.signupAdvance(ctx, userID, "expected_members", n, "consent") {
			return fail
		}
		pkgName := ""
		if st.PackageID != nil {
			_ = s.db.QueryRow(ctx, `SELECT name FROM packages WHERE id = $1`, *st.PackageID).Scan(&pkgName)
		}
		return []linebot.Message{linebot.TextQuick(
			fmt.Sprintf(msgSignupConsent, pkgName, st.Name, st.OwnerName, st.OwnerEmail, n),
			linebot.QuickReply{Label: "ยินยอม", Text: "ยินยอม"},
			linebot.QuickReply{Label: "ยกเลิก", Text: "ยกเลิก"})}
	case "consent":
		if !isConsent(text) {
			return []linebot.Message{linebot.TextQuick(msgSignupAskAgain,
				linebot.QuickReply{Label: "ยินยอม", Text: "ยินยอม"},
				linebot.QuickReply{Label: "ยกเลิก", Text: "ยกเลิก"})}
		}
		return s.signupFinish(ctx, userID, st)
	}
	s.signupClear(ctx, userID)
	return fail
}

func (s *Server) signupFinish(ctx context.Context, userID string, st *signupState) []linebot.Message {
	if st.PackageID == nil {
		s.signupClear(ctx, userID)
		return textMessages(msgSignupPkgGone)
	}
	in := requestInput{
		Name:            st.Name,
		OwnerName:       st.OwnerName,
		OwnerEmail:      st.OwnerEmail,
		ExpectedMembers: st.Members,
		PackageID:       *st.PackageID,
		Consent:         true,
	}
	_, code, price, err := s.insertRequest(ctx, in, userID)
	if errors.Is(err, errPackageUnavailable) {
		s.signupClear(ctx, userID)
		return textMessages(msgSignupPkgGone)
	}
	if err != nil {
		log.Printf("signup finish: %v", err)
		return textMessages(msgTryAgain) // the answers are kept: pressing ยินยอม again retries
	}
	s.signupClear(ctx, userID)
	msgs := textMessages(fmt.Sprintf(msgSignupDone, st.Name, code))
	return append(msgs, s.paymentMsgs(ctx, st.Name, code, price)...)
}

// paymentMsgs: how to pay. The QR is sent as a picture when the public address is HTTPS (LINE only
// shows pictures from HTTPS); otherwise the customer gets the web payment page link instead.
func (s *Server) paymentMsgs(ctx context.Context, name, code string, amount int64) []linebot.Message {
	cfg := s.getPaymentSettings(ctx)
	if cfg.PromptPayID == "" {
		return textMessages(fmt.Sprintf(msgPayPreparing, float64(amount)/100))
	}
	head := fmt.Sprintf("คำขอ \"%s\" ยอดชำระ %.0f บาท\nสแกน QR ด้านล่างด้วยแอปธนาคารได้เลยค่ะ (ยอดอยู่ใน QR แล้ว)", name, float64(amount)/100)
	if cfg.AccountName != "" {
		head += "\nชื่อบัญชีรับเงิน: " + cfg.AccountName
	}
	msgs := textMessages(head)
	base := strings.TrimRight(s.cfg.PublicWebURL, "/")
	if strings.HasPrefix(base, "https://") {
		msgs = append(msgs, linebot.Image(base+"/api/public/requests/"+code+"/qr.png"))
		return append(msgs, linebot.Text(msgSlipHint+"\n(ถ้าไม่เห็น QR เปิดที่ "+base+"/#pay="+code+" )"))
	}
	return append(msgs, linebot.Text("เปิดหน้าชำระเงินเพื่อสแกน QR ที่ "+base+"/#pay="+code+"\n"+msgSlipHint))
}

// paymentMessages answers the "ชำระเงิน" button: the QR again when a payment is still open.
func (s *Server) paymentMessages(ctx context.Context, userID string) []linebot.Message {
	var name, code string
	var amount int64
	err := s.db.QueryRow(ctx,
		`SELECT c.name, COALESCE(c.request_code, ''), pay.amount_satang
		   FROM clients c
		   JOIN LATERAL (SELECT status, amount_satang FROM payments WHERE client_id = c.id ORDER BY created_at DESC LIMIT 1) pay ON true
		  WHERE c.owner_line_user_id = $1 AND pay.status = 'pending'
		    AND c.status IN ('awaiting_payment', 'creating_oa', 'ready')
		  ORDER BY c.created_at DESC LIMIT 1`, userID).Scan(&name, &code, &amount)
	if err != nil || code == "" || s.getPaymentSettings(ctx).PromptPayID == "" {
		return textMessages(s.paymentText(ctx, userID)...)
	}
	return s.paymentMsgs(ctx, name, code, amount)
}

// storefrontSlip handles a picture sent to the storefront OA: it is the payment slip of the
// customer's newest request that still waits for payment (or whose slip was rejected).
func (s *Server) storefrontSlip(ctx context.Context, token, userID, messageID string) []linebot.Message {
	var id, name, code string
	err := s.db.QueryRow(ctx,
		`SELECT c.id::text, c.name, COALESCE(c.request_code, '') FROM clients c
		  WHERE c.owner_line_user_id = $1 AND c.status IN ('awaiting_payment', 'creating_oa', 'ready')
		    AND EXISTS (SELECT 1 FROM payments p WHERE p.client_id = c.id AND p.status IN ('pending', 'verifying'))
		  ORDER BY c.created_at DESC LIMIT 1`, userID).Scan(&id, &name, &code)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("slip target: %v", err)
		}
		return textMessages(msgNoSlipTarget)
	}
	buf, err := linebot.GetContent(ctx, token, messageID, maxSlipBytes)
	if errors.Is(err, linebot.ErrTooLarge) {
		return textMessages(msgSlipTooLarge)
	}
	if err != nil {
		log.Printf("slip download: %v", err)
		return textMessages(msgTryAgain)
	}
	ct := http.DetectContentType(buf)
	if ct != "image/jpeg" && ct != "image/png" {
		return textMessages(msgSlipBadType)
	}
	if err := s.storeSlip(ctx, id, name, code, buf, ct, false); err != nil {
		if errors.Is(err, errTooManySlips) {
			return textMessages(msgSlipTooMany)
		}
		log.Printf("store slip: %v", err)
		return textMessages(msgTryAgain)
	}
	return textMessages(msgSlipReceived)
}

// ---- small pure helpers (unit tested) ----

// pickPackage returns the index chosen by a number (1-based) or by name, or -1.
// cleanShortText trims a free-text answer and accepts 1-100 characters.
func cleanShortText(text string) (string, bool) {
	v := strings.TrimSpace(text)
	n := len([]rune(v))
	return v, n >= 1 && n <= 100
}

// pickPackage understands "1", "team", "เลือก starter", "เอาข้อ 2", "แพ็กเกจ business ค่ะ".
func pickPackage(text string, names []string) int {
	t := strings.TrimSpace(text)
	if n, err := strconv.Atoi(t); err == nil {
		if n >= 1 && n <= len(names) {
			return n - 1
		}
		return -1
	}
	idx, named := findPackageMention(normalizeFree(text), names)
	if named == 1 {
		return idx
	}
	if named > 1 || strings.Contains(text, "คน") {
		return -1
	}
	if n, ok := oneNumber(text); ok && n >= 1 && n <= len(names) {
		return n - 1
	}
	return -1
}

// parseMembers accepts "10", "10 คน", "ประมาณ 20 คนค่ะ".
func parseMembers(text string) (int, bool) {
	n, ok := oneNumber(text)
	if !ok || n < 1 || n > 10000 {
		return 0, false
	}
	return n, true
}
