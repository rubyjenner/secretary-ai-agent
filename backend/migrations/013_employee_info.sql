-- ข้อมูลพนักงาน แวนเนส พลัส: OA แยกต่างหากสำหรับค้นการ์ดพนักงาน (ดูอย่างเดียว)
-- ข้อมูลพนักงานอยู่ใน Google Sheet (ไม่เก็บในฐานข้อมูล) ที่นี่เก็บแค่ OA และรายชื่อผู้มีสิทธิ์ดู
-- รันด้วยมือ:  Get-Content -Encoding UTF8 backend/migrations/013_employee_info.sql | docker compose exec -T db psql -U secretary -d secretary
-- รันซ้ำได้ ถ้าเคยรัน 013 รุ่นแรก (patch16) ไปแล้ว ตาราง employees / employee_fields ที่เหลือไม่ถูกใช้ ไม่เป็นไร

-- line_channels รองรับ OA ชนิดใหม่ 'empinfo' (ไม่ผูกกับลูกค้า เหมือน storefront)
DO $$
DECLARE c record;
BEGIN
  FOR c IN SELECT conname FROM pg_constraint WHERE conrelid = 'line_channels'::regclass AND contype = 'c' LOOP
    EXECUTE format('ALTER TABLE line_channels DROP CONSTRAINT %I', c.conname);
  END LOOP;
END $$;
ALTER TABLE line_channels
  ADD CONSTRAINT line_channels_kind_check CHECK (kind IN ('storefront','client','empinfo')),
  ADD CONSTRAINT line_channels_owner_check CHECK ((kind IN ('storefront','empinfo')) = (client_id IS NULL));

-- คน (LINE) ที่ขอดูข้อมูลผ่านบอท ต้องให้แอดมินอนุมัติก่อน
CREATE TABLE IF NOT EXISTS employee_viewers (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  line_user_id text NOT NULL UNIQUE,
  display_name text NOT NULL DEFAULT '',
  status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','blocked')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  decided_at   timestamptz
);
