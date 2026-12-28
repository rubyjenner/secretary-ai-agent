-- ลบเฉพาะทีมทดสอบที่ระบุชื่อด้านล่าง (พร้อมข้อมูลลูก ๆ ของทีมนั้น)
-- ไม่แตะ: บอทข้อมูลพนักงาน (empinfo), ทีมอื่นที่ไม่ได้ระบุชื่อ, ข้อมูลของพี่เลี้ยง
-- แก้รายชื่อในบรรทัด names ให้ตรงกับทีมของคุณเองเท่านั้น แล้วค่อยรัน
-- อย่าเก็บไฟล์นี้ใน backend/migrations
DO $$
DECLARE
  names text[] := ARRAY['tom', 'Tom'];   -- <<< แก้ตรงนี้
  ids uuid[];
  t record;
  pass int;
BEGIN
  SELECT array_agg(id) INTO ids FROM clients WHERE name = ANY(names);
  IF ids IS NULL THEN
    RAISE NOTICE 'ไม่พบทีมตามชื่อที่ระบุ';
    RETURN;
  END IF;
  IF EXISTS (SELECT 1 FROM line_channels WHERE kind = 'empinfo' AND client_id = ANY(ids)) THEN
    RAISE EXCEPTION 'หยุด: ทีมที่ระบุผูกกับบอทข้อมูลพนักงาน';
  END IF;
  FOR pass IN 1..6 LOOP
    FOR t IN
      SELECT table_name FROM information_schema.columns
       WHERE table_schema = 'public' AND column_name = 'client_id' AND table_name <> 'clients'
    LOOP
      BEGIN
        EXECUTE format('DELETE FROM %I WHERE client_id = ANY($1)', t.table_name) USING ids;
      EXCEPTION WHEN foreign_key_violation THEN
        NULL; -- ลองใหม่รอบถัดไป
      END;
    END LOOP;
  END LOOP;
  DELETE FROM clients WHERE id = ANY(ids);
  RAISE NOTICE 'ลบทีมแล้ว % ทีม', array_length(ids, 1);
END $$;
