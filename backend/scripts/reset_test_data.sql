-- ล้างข้อมูลทดสอบ: ลบลูกค้าทั้งหมดและทุกตารางที่ผูกกับลูกค้า (TRUNCATE ... CASCADE)
-- แล้วสร้างลูกค้าตัวอย่าง (mock) ขึ้นใหม่
-- คงไว้: ช่อง LINE หน้าร้าน (kind = 'storefront'), packages, settings, platform_admins, คลังเอกสารกลาง
-- ห้ามรันกับฐานข้อมูลที่มีลูกค้าจริง สำรองก่อนด้วย pg_dump (ดู README หัวข้อ "ล้างข้อมูลทดสอบ")
BEGIN;

-- ช่องหน้าร้านผูกอยู่กับตารางเดียวกัน จึงเก็บไว้ชั่วคราวแล้วใส่กลับหลังล้าง
CREATE TEMP TABLE keep_storefront ON COMMIT DROP AS
  SELECT * FROM line_channels WHERE kind = 'storefront';

TRUNCATE clients CASCADE;

INSERT INTO line_channels SELECT * FROM keep_storefront;

-- คำตอบที่คนกำลังกรอกอยู่ในแชตสมัคร (ไม่ผูกกับลูกค้า)
DELETE FROM signup_sessions;

-- ข้อมูลตัวอย่าง (เหมือนใน migration 001)
INSERT INTO clients (id, name, status, owner_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'ลูกค้าตัวอย่าง', 'ready', 'คุณตัวอย่าง (mock)');
INSERT INTO qa_items (client_id, question, answer, category, keywords) VALUES
  ('11111111-1111-1111-1111-111111111111', 'ลางานต้องแจ้งล่วงหน้ากี่วัน', 'ตัวอย่างคำตอบ (ข้อมูลจำลอง)', 'ลางาน', ARRAY['ลา','ลาป่วย','ลากิจ']);

COMMIT;
