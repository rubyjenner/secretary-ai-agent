# Secretary AI Agent

เว็บแอปบริการ "เลขา AI" ผ่าน LINE: ลูกค้าแต่ละรายขอใช้บริการที่ LINE OA #1 (หน้าร้านกลาง) ชำระเงิน แล้วได้ LINE OA เลขาของตัวเอง ใช้งานเฉพาะทีมของลูกค้ารายนั้น ไม่เกี่ยวกับลูกค้ารายอื่น

เอกสารดีไซน์: "Secretary AI Agent: เอกสารดีไซน์ ฉบับร่าง 2"

## สถานะ (24 Nov 2026)

**เสร็จแล้ว (โครง)**
- โครงโปรเจกต์: `backend/` (Go + Fiber + pgx), `frontend/` (React + Vite + TypeScript), `docker-compose.yml` (Postgres + backend)
- schema ฐานข้อมูลร่างแรก `backend/migrations/001_init.sql` (ทุกตารางของลูกค้ามี `client_id`) พร้อมข้อมูลจำลอง 1 ลูกค้า
- LINE webhook แยกตาม OA: `POST /webhook/:channelId` ค้นหา secret ของ OA นั้น และตรวจ `X-Line-Signature` แล้ว
- API ตัวอย่างที่ทำงานจริง: `GET/POST /api/client/qa` (กรองด้วย `client_id`), `/healthz`
- หน้า admin 2 มุมมอง (ส่วนกลาง / ลูกค้า) ใช้ข้อมูลจำลอง build ผ่านแล้ว

**ยังไม่ได้ทำ (เว้นไว้รอถาม partner)**
- logic ทั้งหมดใน webhook (OA #1 และ OA เลขา), การจับคู่ Q&A, เมนู a–f
- ล็อกอินจริง (ตอนนี้ dev ใช้ header `X-Client-ID` เท่านั้น และถูกปิดเมื่อ `APP_ENV` ไม่ใช่ `dev`)
- การเข้ารหัส token/secret ของ LINE (`internal/secrets` ยัง pass-through ห้ามใช้จริง)
- ชำระเงิน, การสร้าง/ผูก LINE OA ให้ลูกค้า, ระบบเชิญสมาชิก, audit log

**หมายเหตุ:** ฝั่ง Go ยังไม่ได้ compile (เครื่องที่สร้างไม่มี Go และออก proxy ไม่ได้) รัน `go mod tidy` แล้ว `go build ./...` ก่อนเป็นอย่างแรก ฝั่ง frontend build ผ่านแล้ว

## รัน

```bash
cp .env.example .env
docker compose up --build        # db :5432, backend :8080
curl localhost:8080/healthz
curl -H "X-Client-ID: 11111111-1111-1111-1111-111111111111" localhost:8080/api/client/qa

cd frontend && npm install && npm run dev   # http://localhost:5173
```

## ถัดไป

1. compile backend, ลอง docker compose
2. ถาม partner/พี่ (ด้านล่าง) แล้วเติม logic ตามคำตอบ
3. เฟส 1: ล็อกอิน, เข้ารหัส secret, webhook ตอบทักทายได้ทั้ง OA #1 และ OA ทดสอบของลูกค้า
4. เฟส 2: Q&A ครบ (หน้า admin + จับคู่ 2 รอบ + คิวที่ตอบไม่ได้)

## คำถามสำหรับพรุ่งนี้

1. โมเดล: ลูกค้าแต่ละรายมี LINE OA เลขาของตัวเองจริงหรือไม่ (หรือ OA เดียวแยกลูกค้าในระบบ)
2. การสร้าง LINE OA ให้ลูกค้า: ทีมงานสร้างให้, ลูกค้าสร้างเอง, หรือมีช่องทางของ LINE ที่ทำอัตโนมัติได้ (ยังไม่พบ API สาธารณะ)
3. แพ็กเกจ ค่าบริการ ช่องทางชำระเงิน และใครยืนยันยอด
4. ใครจ่ายค่าข้อความ LINE ของแต่ละ OA
5. สมาชิกเข้าทีมด้วยรหัสเชิญได้เลย หรือ admin ลูกค้าต้องอนุมัติ
6. "Application" คืออะไร ใครอนุมัติ / นัดหมายใช้ปฏิทินอะไร / เอกสารมีอะไรบ้าง
7. รายการ Q&A ชุดแรก และใครดูแล PDPA
