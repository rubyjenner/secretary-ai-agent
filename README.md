# Secretary AI Agent

เว็บแอปบริการ "เลขา AI" ผ่าน LINE: ลูกค้าแต่ละรายขอใช้บริการที่ LINE OA #1 (หน้าร้านกลาง) ชำระเงิน แล้วได้ LINE OA เลขาของตัวเอง ใช้งานเฉพาะทีมของลูกค้ารายนั้น ไม่เกี่ยวกับลูกค้ารายอื่น

เอกสารดีไซน์: "Secretary AI Agent: เอกสารดีไซน์ ฉบับร่าง 2"

## สถานะ (1 Dec 2026)

โฟกัสตอนนี้: **ตัวหลัก = หน้าร้าน (market place / LINE OA #1)** ฝั่งเลขา (เมนู a–f) ยังไม่เริ่ม ตามที่พี่บอก

**เสร็จแล้ว**
- โครงโปรเจกต์: `backend/` (Go + Fiber + pgx), `frontend/` (React + Vite + TypeScript), `docker-compose.yml`
- ทดสอบแล้ว (25 Nov): docker compose up, `/healthz`, `/api/client/qa`, frontend รันได้, push GitHub (private)
- **หน้าร้านฝั่ง backend (26 Nov)** — ทดสอบแล้วกับ LINE OA ทดสอบ (@511uuhsq): บอทตอบเมนู, ส่งลิงก์ฟอร์ม, ผูกรหัสคำขอกับบัญชี LINE, ชำระเงินจำลองแล้วสถานะเปลี่ยนเป็น "กำลังตั้งค่า LINE OA เลขาให้" ตาม flow เหลือขั้นผูก OA ในหน้าส่วนกลาง
  - แพ็กเกจ (ข้อมูลจำลอง) และ `POST /api/public/requests` ขอใช้บริการ ได้รหัสคำขอ 6 ตัวอักษร (ต้องติ๊กยินยอม PDPA)
  - `GET /api/public/requests/:code` ติดตามสถานะ
  - flow ไม่มีขั้นอนุมัติ: ขอใช้บริการ → `awaiting_payment` → ชำระเงิน → `creating_oa` อัตโนมัติ → คนผูก LINE OA → `ready`
  - `POST /api/dev/requests/:code/pay` จำลองการชำระเงิน (เฉพาะ `APP_ENV=dev`)
  - `POST /api/platform/clients/:id/channel` ผูก LINE OA ที่สร้างแล้วเข้ากับลูกค้า (ขั้น "สร้าง OA" แบบกึ่งอัตโนมัติ)
  - บอท LINE OA #1 ตอบเมนู 6 ปุ่ม: ข้อมูลบริการ, แพ็กเกจและค่าบริการ, ขอใช้บริการ, ชำระเงิน, สถานะและบริการของฉัน, ติดต่อทีมงาน และผูกรหัสคำขอกับบัญชี LINE
- **หน้าเว็บ**: แท็บ "หน้าร้าน" (เลือกแพ็กเกจ กรอกฟอร์ม ติดตามสถานะ ปุ่มจำลองชำระเงิน) และ "ส่วนกลาง" (คำขอตามขั้นตอน + ผูก LINE OA) ต่อ backend จริง build ผ่านแล้ว ส่วน "ลูกค้า" (Q&A, สมาชิก, เมนู a–f) ยังเป็นข้อมูลจำลอง

- **ธีมหน้าเว็บ**: ใช้ธีมเขียวโปร่งแสง (`frontend/src/styles.css`) จัดหน้า "หน้าร้าน" ใหม่เป็น 3 ขั้นพร้อมแถบขั้นตอน และเพิ่ม style ปุ่ม/ช่องติ๊กที่เคยไม่แสดงผลถูกต้อง

- **ความปลอดภัย (27 Nov)**
  - เข้ารหัส Channel secret / access token ของ LINE ด้วย AES-256-GCM (`internal/secrets`) ใช้กุญแจจาก `SECRET_KEY`; ตอน backend เริ่มทำงาน ค่าที่เคยเก็บเป็นข้อความธรรมดา (เช่นแถวที่ INSERT เอง) จะถูกเข้ารหัสให้อัตโนมัติ
  - ล็อกอินส่วนกลาง: `POST /api/auth/login` (อีเมล + รหัสผ่าน ≥ 12 ตัว, PBKDF2-SHA256 600,000 รอบ) ได้ session แบบ HttpOnly cookie (SameSite=Strict, อายุ 8 ชม.) ใช้กับ `/api/platform/*` ทั้งหมด จำกัด 5 ครั้ง/นาทีต่อ IP; แอดมินที่ถูกลบจะเข้าไม่ได้ทันที
  - สร้างแอดมินคนแรกผ่าน `BOOTSTRAP_ADMIN_EMAIL` / `BOOTSTRAP_ADMIN_PASSWORD` ใน `.env` (สร้างเฉพาะตอนยังไม่มีแอดมิน)
  - แก้เมนู "ชำระเงิน" ของบอท: ถ้าชำระแล้วจะบอกสถานะ แทนตอบว่า "ยังไม่มีคำขอที่รอชำระเงิน"
  - ทดสอบ: unit test ผ่าน (PBKDF2 ตรงกับค่าอ้างอิงจาก Python, JWT, AES-GCM) และ backend ทั้งหมด `go build` + `go vet` ผ่านในสภาพแวดล้อมตรวจสอบ และทดสอบในเครื่องแล้ว (30 Nov): ล็อกอินหน้าส่วนกลางได้ และบอท LINE ยังตอบได้หลังเข้ารหัสค่า LINE (backend ถอดรหัส secret/token ได้ถูกต้อง) ทดสอบขั้นผูก LINE OA แล้ว (1 Dec) ยังไม่ได้ทดสอบซ้ำ: เมนู "ชำระเงิน" หลังแก้

- **แจ้งสถานะอัตโนมัติ + ติดต่อทีมงาน (เขียน 30 Nov; ทดสอบกับ LINE จริงแล้ว 1 Dec: คุยโต้ตอบกับทีมงานในแชตได้ และลูกค้าได้ข้อความ "พร้อมใช้งาน" พร้อมลิงก์เพิ่มเพื่อนหลังผูก OA)**
  - เมื่อชำระเงินสำเร็จ บอทส่งข้อความหาลูกค้าเอง ("ได้รับการชำระเงินแล้ว กำลังตั้งค่า OA") และเมื่อผูก LINE OA เสร็จ ส่งข้อความ "พร้อมใช้งาน" พร้อมลิงก์เพิ่มเพื่อน OA เลขา ส่งเฉพาะเมื่อสถานะเปลี่ยนจริง (ถ้า payment gateway ยิงซ้ำจะไม่ส่งซ้ำ) และส่งเฉพาะลูกค้าที่ผูกบัญชี LINE ไว้ (ส่งรหัสคำขอในแชตแล้ว)
  - ข้อความที่บอทส่งเอง (push) **นับโควตาข้อความของ LINE OA** ต่างจากการตอบกลับ (reply) ที่ไม่นับ
  - ปุ่ม "ติดต่อทีมงาน": บอทให้พิมพ์ข้อความ (ภายใน 10 นาที) แล้วเก็บไว้ ผู้ใช้ส่งได้ไม่เกิน 5 ข้อความต่อชั่วโมง; หน้าส่วนกลางมีเมนูใหม่ "ข้อความถึงทีมงาน" ดูข้อความ ตอบกลับไปที่แชต LINE ของผู้ใช้ และปิดเรื่อง (ถ้าส่งไป LINE ไม่สำเร็จ เรื่องจะยังไม่ถูกปิด)
  - ตารางใหม่ใน `backend/migrations/003_support.sql` — **ฐานข้อมูลเดิมต้องรันไฟล์นี้เอง** (ดูหัวข้อ "รัน")

- **OA เลขา: Q&A + เชิญสมาชิก (เขียน 30 Nov, ทดสอบกับ LINE จริง 1 Dec)**
  - webhook ของ OA ลูกค้า (`kind='client'`) ตอบแล้ว (`internal/server/secretary.go`) ลูกค้า (tenant) มาจากช่องที่ event เข้ามาเท่านั้น ไม่ใช่จากข้อความ
  - ใครใช้ได้: **เจ้าของ** (`clients.owner_line_user_id` คือคนที่ส่งรหัสคำขอใน OA #1) และ **สมาชิกที่ active** นอกนั้นได้ข้อความให้ส่งรหัสเชิญ; สมาชิกที่ถูกปิด (`disabled`) เข้าเองใหม่ด้วยรหัสไม่ได้ **ต้องสร้าง OA เลขาไว้ใต้ LINE Provider เดียวกับ OA #1** เพราะ LINE user id จะเท่ากันทุก OA ใน Provider เดียวกัน ระบบจึงจำเจ้าของได้
  - เชิญสมาชิก: เจ้าของพิมพ์ `เชิญสมาชิก` ได้รหัส 8 ตัวอักษร ใช้ได้ 1 คน อายุ 7 วัน (เปิดค้างได้ไม่เกิน 20 รหัส) ลูกทีมแอดเพื่อนแล้วส่งรหัสในแชต รหัสผูกกับลูกค้ารายนั้นเท่านั้น รหัสของลูกค้า A ใช้ที่ OA ของ B ไม่ได้ (ยังไม่ตัดสินใจกับ partner: ต้องอนุมัติไหม, เจ้าของนับรวมใน `max_members` ไหม, ฟอร์ม PDPA ของสมาชิก)
  - Q&A: จับคู่ 2 รอบใน `internal/qamatch` (รอบ 1 คำถามตรงกับคีย์เวิร์ด, รอบ 2 ความคล้ายของข้อความ) ถ้าคะแนนใกล้กันจะถามกลับว่าหมายถึงข้อไหน (สูงสุด 3 ข้อ) ถ้าไม่เจอจะเก็บใน `qa_unanswered` (ข้อความเดิมที่ยังเปิดอยู่เก็บครั้งเดียว ไม่เขียนข้อความผู้ใช้ลง log) เคารพ `team_ids` (เจ้าของเห็นทุกทีม)
  - เมนู Sales Campaign / Training / Application / Appointment / Documents ตอบว่า "ยังอยู่ระหว่างพัฒนา" ปุ่ม Rich menu ต้องเป็น action แบบข้อความ ส่งตรงกับชื่อเมนูและ `Q&A`
  - `GET /api/client/qa/unanswered` และ `GET /api/client/members` ดึงข้อมูลจริงแล้ว (ไม่ใช่ stub)
  - รันเทสต์ฐานข้อมูล: `TEST_DATABASE_URL=postgres://secretary:secretary@localhost:5432/secretary go test ./internal/server -run Secretary` (ข้ามอัตโนมัติถ้าไม่ตั้งค่า) ไม่ต้องรัน migration เพิ่ม ใช้ตาราง `invites`, `members`, `qa_unanswered` ที่มีอยู่แล้ว เทสต์สร้างลูกค้า `T-A`/`T-B` แล้วลบทิ้งตอนจบ (เวอร์ชันแรกลบไม่สำเร็จเพราะปิดการเชื่อมต่อก่อนขั้นล้าง แก้แล้ว) **ควรรันกับฐานข้อมูลแยกจากข้อมูลจริง** ถ้าเคยรันเวอร์ชันแรก ให้ลบขยะตามหัวข้อ "ล้างข้อมูลทดสอบ" ด้านล่าง
  - **ผลทดสอบกับ LINE จริง (1 Dec, OA ทดสอบ @834hnacl)**: เจ้าของถามตรงคำถามและถามด้วยคำที่มีคีย์เวิร์ดแล้วได้คำตอบ, คำถามที่ไม่มีใน Q&A ได้ข้อความรับเรื่องและถูกเก็บใน `qa_unanswered`, เมนู Training ตอบ "ยังอยู่ระหว่างพัฒนา", `เชิญสมาชิก` ได้รหัส ส่วนฝั่งสมาชิก (ส่งรหัสเข้าร่วม, ถามคำถาม, ไม่มีสิทธิ์เชิญ, รหัสใช้ซ้ำไม่ได้) ทดสอบด้วย event จำลองที่เซ็นลายเซ็นถูกต้องกับฐานข้อมูลจริง **ยังไม่ได้ทดสอบกับบัญชี LINE ที่สองจริง** (ข้อความตอบกลับถึงสมาชิกจริงหรือไม่)

**ตัดสินใจแล้ว (จากพี่)**
- ชำระเงินเรียบร้อยแล้วดำเนินการต่อได้เลยโดยไม่ต้องอนุมัติ ยกเว้นเคสที่ต้องใช้คนทำ
- ตัวหลัก (หน้าร้าน) ทำก่อนฝั่งเลขา
- เมนู 6 ปุ่มของหน้าร้านผ่านแล้ว (พี่ตอบ "โอเค" 26 Nov): ข้อมูลบริการ, แพ็กเกจและค่าบริการ, ขอใช้บริการ, ชำระเงิน, สถานะและบริการของฉัน, ติดต่อทีมงาน

**ยังไม่ได้ทำ**
- ล็อกอินฝั่งลูกค้า (client admin / สมาชิก) — ตอนนี้ `/api/client/*` ใช้ header `X-Client-ID` เฉพาะ `APP_ENV=dev` ต้องทำพร้อมฝั่งเลขา
- ลิงก์ฟอร์มที่บอทส่งเป็น `PUBLIC_WEB_URL` (ค่าเริ่มต้น localhost เปิดจากมือถือไม่ได้) ทดสอบบนมือถือต้องเปิด ngrok ให้หน้าเว็บ (พอร์ต 5173) แล้วตั้งค่านี้ บัญชี ngrok ฟรีมีโดเมนเดียว ถ้าจะใช้ tunnel เดียวทั้งหน้าเว็บและ webhook ต้องเพิ่ม `"/webhook": "http://localhost:8080"` ใน `server.proxy` ของ `frontend/vite.config.ts` (ตอนนี้ proxy เฉพาะ `/api`)
- ยังไม่ได้ยืนยันว่า OA หน้าร้านกับ OA เลขาอยู่ LINE Provider เดียวกัน LINE user id แยกตาม Provider ตอนทดสอบ id ของเจ้าของใน OA เลขาไม่ตรงกับที่เก็บจาก OA หน้าร้าน จึงตั้ง `clients.owner_line_user_id` ด้วยมือ ซึ่งทำให้ข้อความแจ้งสถานะจาก OA หน้าร้านส่งหาเจ้าของไม่ถึงถ้าเป็นคนละ Provider
- `attachChannel` ยังไม่ตัดช่องว่างหน้า-หลังของ Channel secret / access token (ตัด `channel_id` กับ `basic_id` เท่านั้น) และผูกซ้ำไม่ได้เมื่อสถานะเป็น `ready`
- ข้อจำกัดที่รู้: rate limit นับตาม IP ที่ backend เห็น (หลัง ngrok/proxy ทุกคนจะใช้โควตาร่วมกัน ต้องตั้งค่า proxy header ตอนขึ้นระบบจริง)
- ช่องทางชำระเงินจริงและ webhook ยืนยันยอด (`markPaid` พร้อมให้เรียก)
- ผูกรหัสคำขอกับ LINE ด้วยการล็อกอิน (ตอนนี้รหัสเป็นหลักฐานเดียว)
- ฝั่งเลขา: เมนู a–e (Sales Campaign ฯลฯ), ล็อกอินเว็บฝั่งลูกค้าแล้วต่อหน้า Q&A/สมาชิก/คำถามที่ตอบไม่ได้กับ backend จริง (ตอนนี้หน้าเว็บฝั่งลูกค้ายังเป็นข้อมูลจำลอง จึงต้องใส่ Q&A เริ่มต้นผ่าน SQL), ปุ่มเปลี่ยนคำถามที่ตอบไม่ได้เป็น Q&A, ปิด/ลบสมาชิก
- ข้อความบอท/ชื่อแพ็กเกจ/ราคาเป็นร่าง รอตกลงกับ partner

## รัน

ตั้งค่า `.env` (ดู `.env.example`) **ก่อนรันครั้งแรกหลังอัปเดต 27 Nov** — backend จะไม่เริ่มถ้าไม่มี `SECRET_KEY`:

```powershell
# สร้างกุญแจ (PowerShell) แล้วใส่ใน .env เป็น SECRET_KEY=...
$b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [Convert]::ToBase64String($b)
```
- `SECRET_KEY` เก็บสำรองไว้ในที่ปลอดภัย ถ้าทำหาย ค่า LINE ที่เข้ารหัสไว้จะถอดไม่ได้ (ต้องกรอกใหม่) และห้ามเปลี่ยนค่าหลังเริ่มใช้งาน
- `BOOTSTRAP_ADMIN_EMAIL` / `BOOTSTRAP_ADMIN_PASSWORD` (ยาว ≥ 12 ตัว) สำหรับแอดมินคนแรก เริ่ม backend หนึ่งครั้งแล้วลบรหัสผ่านออกจาก `.env`

```bash
docker compose up --build        # db :5432, backend :8080
curl localhost:8080/healthz
curl localhost:8080/api/public/packages

cd frontend && npm install && npm run dev   # http://localhost:5173
```

ใน PowerShell ใช้ `curl.exe` แทน `curl`

**ฐานข้อมูลเดิมที่มีข้อมูลอยู่แล้ว** ไฟล์ migration ใน `backend/migrations/` ทำงานอัตโนมัติเฉพาะตอนสร้างฐานข้อมูลใหม่ ถ้ามีฐานข้อมูลอยู่แล้ว ให้รันไฟล์ใหม่ด้วยมือ **โดยไม่ต้องล้างข้อมูล** (ตัวอย่างสำหรับ 003):
```powershell
Get-Content -Encoding UTF8 backend\migrations\003_support.sql | docker compose exec -T db psql -U secretary -d secretary
```
ควรขึ้น `CREATE TABLE` สองครั้งกับ `CREATE INDEX` ห้ามรันซ้ำ (จะ error ว่ามีตารางแล้ว) ส่วนการล้างทั้งหมดด้วย `docker compose down -v` จะลบข้อมูลทดสอบรวมถึงช่อง LINE ที่ลงทะเบียนไว้ ต้องลงทะเบียนใหม่

ลองทั้งเส้นทางบนหน้าเว็บ: แท็บ "หน้าร้าน" ส่งคำขอ → กด "จำลองชำระเงิน" → แท็บ "ส่วนกลาง" (ล็อกอินด้วยแอดมินที่สร้างไว้) จะเห็นสถานะ "กำลังสร้าง OA" → กด "ผูก LINE OA" (ใส่ค่าอะไรก็ได้ตอนทดสอบ) → สถานะเป็น "พร้อมใช้งาน"

### ต่อ LINE OA หน้าร้านจริง
1. สร้าง LINE OA ตัวแรกที่ LINE Official Account Manager แล้วเปิดใช้ Messaging API (เลือก Provider ที่จะใช้ร่วมกับ OA ลูกค้าทุกตัว ย้ายภายหลังไม่ได้)
2. เก็บค่า 3 อย่างจาก LINE Developers Console: **Channel ID** และ **Channel secret** (แท็บ Basic settings) กับ **Channel access token** (แท็บ Messaging API กด Issue)
3. เปิดให้ LINE เรียกเครื่องเราได้ เช่น `ngrok http 8080` จะได้ URL แบบ `https://xxxx.ngrok-free.app` แล้วตั้ง `PUBLIC_WEB_URL` ใน `.env` เป็นที่อยู่ที่ลูกค้าเปิดหน้าเว็บได้
4. ลงทะเบียนช่องของหน้าร้านในฐานข้อมูล (ใส่เป็นข้อความธรรมดาได้ backend จะเข้ารหัสให้ตอนเริ่มทำงานครั้งถัดไป — restart backend หลัง INSERT):
```bash
docker compose exec db psql -U secretary -d secretary -c "INSERT INTO line_channels (kind, channel_id, channel_secret_enc, access_token_enc, basic_id) VALUES ('storefront', '<Channel ID>', '<Channel secret>', '<Channel access token>', '@xxxx');"
```
5. ที่แท็บ Messaging API ตั้ง Webhook URL เป็น `https://xxxx.ngrok-free.app/webhook/<Channel ID>` กด Verify (ต้องได้ Success) แล้วเปิด Use webhook ปิด Auto-reply messages และ Greeting message ของ LINE เพื่อไม่ให้ตอบซ้อนกับบอท
6. สร้าง Rich menu 6 ปุ่มใน LINE Official Account Manager ให้แต่ละปุ่มเป็น action แบบ **ข้อความ (Text)** ที่ส่งตรงกับชื่อเมนู: ข้อมูลบริการ, แพ็กเกจและค่าบริการ, ขอใช้บริการ, ชำระเงิน, สถานะและบริการของฉัน, ติดต่อทีมงาน
7. ทดสอบ: แอดเพื่อน OA แล้วกดเมนู ควรได้คำตอบจากบอท

ชื่อเมนูใน LINE อาจต่างจากที่เขียนเล็กน้อยตามเวอร์ชันของหน้าจอ

### ต่อ LINE OA เลขาของลูกค้า (ทดสอบ)
1. สร้าง LINE OA ตัวที่สอง **ใต้ Provider เดียวกับ OA หน้าร้าน** แล้วเปิด Messaging API
2. ให้คำขอมีสถานะ "กำลังสร้าง OA" (ส่งคำขอบนหน้าร้าน แล้วกด \"จำลองชำระเงิน\") และให้บัญชีเจ้าของส่งรหัสคำขอ 6 ตัวอักษรใน OA หน้าร้านก่อน
3. หน้า "ส่วนกลาง" กด "ผูก LINE OA" ใส่ Channel ID, Channel secret, Channel access token, Basic ID ของ OA เลขา **คัดลอกด้วยปุ่ม Copy จาก LINE Developers Console** (secret อยู่แท็บ Basic settings, token กด Issue ที่แท็บ Messaging API)
4. ตั้ง Webhook URL เป็น `https://<โดเมน ngrok>/webhook/<Channel ID ของ OA เลขา>` กด Verify (ต้องได้ Success) แล้วเปิด Use webhook และปิด Auto-response กับ Greeting message
5. ใส่ Q&A เริ่มต้น (หน้าเว็บฝั่งลูกค้ายังเป็นข้อมูลจำลอง) ภาษาไทยที่ส่งผ่านท่อ PowerShell อาจเพี้ยน จึงเขียนไฟล์ UTF-8 แล้ว copy เข้าคอนเทนเนอร์:
```powershell
$sql = @'
INSERT INTO qa_items (client_id, question, answer, keywords)
SELECT client_id, 'ลางานต้องแจ้งล่วงหน้ากี่วัน', 'แจ้งล่วงหน้า 3 วันค่ะ', ARRAY['ลา','ลาป่วย','ลากิจ']
FROM line_channels WHERE channel_id = '<Channel ID ของ OA เลขา>';
'@
[IO.File]::WriteAllText("$PWD\seed.sql", $sql, (New-Object Text.UTF8Encoding $false))
docker compose cp seed.sql db:/tmp/seed.sql
docker compose exec db psql -U secretary -d secretary -f /tmp/seed.sql
Remove-Item seed.sql
```
6. ทดสอบ: แอดเพื่อน OA แล้วถามคำถามด้วยบัญชีเจ้าของ (บัญชีเดียวกับที่ส่งรหัสคำขอ) พิมพ์ `เชิญสมาชิก` เพื่อรับรหัส แล้วให้อีกบัญชีส่งรหัสเข้าร่วม ตรวจผลด้วย `SELECT line_user_id, status FROM members;` และ `SELECT text FROM qa_unanswered WHERE NOT resolved;`

ไม่มีบัญชี LINE ที่สอง: ส่ง event จำลองเข้า webhook ด้วยลายเซ็นที่คำนวณจาก Channel secret (HMAC-SHA256 ของ body เข้ารหัส base64 ใส่ header `X-Line-Signature`) ตรรกะและฐานข้อมูลทำงานจริง แต่ข้อความตอบกลับไม่ถึง LINE เพราะ reply token เป็นค่าปลอม

### ปัญหาที่เจอตอนต่อ LINE และวิธีแก้
- **PowerShell: `ngrok` is not recognized** ใช้ `.\ngrok http 8080` ในโฟลเดอร์ที่ติดตั้ง (หรือเพิ่มโฟลเดอร์เข้า PATH)
- **ngrok ERR_NGROK_334 (endpoint already online)** มี ngrok ตัวอื่นใช้โดเมนนี้อยู่ ปิดด้วย Ctrl+C หรือ `Stop-Process -Name ngrok` อย่าใช้ `--pooling-enabled` (webhook จะถูกสุ่มไปคนละ tunnel) บัญชีฟรีได้โดเมนคงที่ (`*.ngrok-free.dev`) URL ไม่เปลี่ยนเมื่อเปิดใหม่ และดูคำขอที่เข้ามาได้ที่ `http://127.0.0.1:4040`
- **Verify ได้ `401 Unauthorized` (log backend: `bad signature`)** Channel secret ที่เก็บไม่ตรงกับที่ LINE ใช้เซ็น (ทดสอบแยกได้ด้วยการยิง webhook เองด้วยลายเซ็นจากค่าที่เก็บ ถ้าได้ 200 แปลว่าค่าในฐานข้อมูลถูกต้องตามที่ใส่) คัดลอก secret จาก Developers Console ของช่องนั้นใหม่ (หรือกด Issue ใหม่) แล้วอัปเดตและรีสตาร์ต:
```powershell
$secret = (Read-Host "Channel secret").Trim()
docker compose exec db psql -U secretary -d secretary -c "UPDATE line_channels SET channel_secret_enc='$secret' WHERE channel_id='<Channel ID>';"
docker compose restart backend
```
  (ใส่ค่าจริง ไม่ใช่ข้อความตัวอย่างที่มี `< >` และ log ต้องขึ้น `secrets: encrypted LINE credentials for 1 channel(s)` หลังรีสตาร์ต; access token อัปเดตแบบเดียวกันที่คอลัมน์ `access_token_enc`)
- **เจ้าของได้ข้อความ "ยังไม่ได้เป็นสมาชิก"** LINE user id แยกตาม Provider เทียบ `source.userId` ใน body ของคำขอที่ `http://127.0.0.1:4040` กับ `SELECT owner_line_user_id FROM clients;` ถ้าต่างกัน ให้ตรวจว่าสอง OA อยู่ Provider เดียวกัน (ย้ายช่องข้าม Provider ไม่ได้) ระหว่างทดสอบตั้งเจ้าของด้วยมือได้ด้วย `UPDATE clients SET owner_line_user_id='<userId>' WHERE id=(SELECT client_id FROM line_channels WHERE channel_id='<Channel ID>');`
- **ล้างข้อมูลทดสอบของ `go test` เวอร์ชันแรก** ลบเฉพาะลูกค้า `T-A`/`T-B` ที่เจ้าของเป็น `U_OWNER_A`/`U_OWNER_B` และข้อมูลที่ผูกอยู่:
```powershell
@'
BEGIN;
DELETE FROM invites       WHERE client_id IN (SELECT id FROM clients WHERE name IN ('T-A','T-B') AND owner_line_user_id IN ('U_OWNER_A','U_OWNER_B'));
DELETE FROM qa_unanswered WHERE client_id IN (SELECT id FROM clients WHERE name IN ('T-A','T-B') AND owner_line_user_id IN ('U_OWNER_A','U_OWNER_B'));
DELETE FROM qa_items      WHERE client_id IN (SELECT id FROM clients WHERE name IN ('T-A','T-B') AND owner_line_user_id IN ('U_OWNER_A','U_OWNER_B'));
DELETE FROM members       WHERE client_id IN (SELECT id FROM clients WHERE name IN ('T-A','T-B') AND owner_line_user_id IN ('U_OWNER_A','U_OWNER_B'));
DELETE FROM teams         WHERE client_id IN (SELECT id FROM clients WHERE name IN ('T-A','T-B') AND owner_line_user_id IN ('U_OWNER_A','U_OWNER_B'));
DELETE FROM clients       WHERE name IN ('T-A','T-B') AND owner_line_user_id IN ('U_OWNER_A','U_OWNER_B');
COMMIT;
'@ | docker compose exec -T db psql -U secretary -d secretary -v ON_ERROR_STOP=1
```
- **เมื่อใช้สมาชิกจำลอง (`Usimulated...`)** ลบหลังทดสอบด้วย `DELETE FROM qa_unanswered WHERE member_id IN (SELECT id FROM members WHERE line_user_id LIKE 'Usimulated%');` ตามด้วย `DELETE FROM invites WHERE used_by IN (SELECT id FROM members WHERE line_user_id LIKE 'Usimulated%');` และ `DELETE FROM members WHERE line_user_id LIKE 'Usimulated%';` (ตามลำดับนี้ เพราะมี foreign key)

## ถัดไป

1. ทดสอบเมนู "ชำระเงิน" ซ้ำหลังแก้ (คำขอที่ชำระแล้วควรตอบสถานะ) และลบ `BOOTSTRAP_ADMIN_PASSWORD` ออกจาก `.env`
2. เลือกช่องทางชำระเงินและต่อ webhook ยืนยันยอด (`markPaid` พร้อมให้เรียก)
3. ปิดงานทดสอบ OA เลขา: ทดสอบสมาชิกด้วยบัญชี LINE ที่สองจริง (ข้อความ "ยินดีต้อนรับเข้าทีม" ต้องถึงสมาชิก), ยืนยันว่าสอง OA อยู่ LINE Provider เดียวกัน, ปิด Greeting message ของ OA เลขา, Reissue Channel secret / access token ที่เคยเปิดเผยระหว่างทดสอบ แล้วอัปเดตด้วยคำสั่งในหัวข้อ "ปัญหาที่เจอตอนต่อ LINE"
4. ล็อกอินฝั่งลูกค้า (ข้อเสนอ ยังไม่ได้ตัดสินใจ: เจ้าของพิมพ์ `เข้าเว็บ` ใน OA เลขาแล้วได้ลิงก์ใช้ได้ครั้งเดียว หมดอายุใน 10 นาที ใช้ตัวตนที่ผ่านการตรวจลายเซ็นของ LINE แล้ว) จากนั้นต่อหน้าเว็บ Q&A / สมาชิก / คำถามที่ตอบไม่ได้ กับ backend จริง และปิดช่อง `X-Client-ID`
5. เมนู a–e ตามที่ partner ตอบ (เริ่มจากความหมายของ "Application")

## คำถามที่ยังเปิดอยู่

1. การสร้าง LINE OA ให้ลูกค้า: ยังไม่พบ API สาธารณะ ตอนนี้ให้คนสร้างแล้วผูกผ่านหน้าส่วนกลาง ยอมรับได้ไหม
2. แพ็กเกจ ค่าบริการ และช่องทางชำระเงินจริง
3. ใครจ่ายค่าข้อความ LINE ของแต่ละ OA
4. เคสไหนบ้างที่ต้องใช้คนทำ (ตอนนี้มี: ผูก OA และตอบข้อความจากปุ่ม "ติดต่อทีมงาน") และใครเป็นคนตอบข้อความเหล่านี้
5. (ฝั่งเลขา) สมาชิกเข้าทีมด้วยรหัสเชิญเลยหรือต้องอนุมัติ, "Application" คืออะไร, ปฏิทิน, เอกสาร, รายการ Q&A ชุดแรก, ผู้ดูแล PDPA