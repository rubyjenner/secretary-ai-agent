
BEGIN;

-- เพิ่มคอลัมน์ที่ระบบ Application ใหม่ต้องใช้
ALTER TABLE applications
  ADD COLUMN IF NOT EXISTS applicant_line_user_id text,
  ADD COLUMN IF NOT EXISTS applicant_name text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS application_type text,
  ADD COLUMN IF NOT EXISTS reviewer_line_user_id text,
  ADD COLUMN IF NOT EXISTS note text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();

-- แปลงข้อมูลประเภทใบสมัครเดิม
UPDATE applications
SET application_type = CASE
  WHEN lower(COALESCE(kind, '')) IN ('fa_prime')
    THEN 'fa_prime'
  WHEN lower(COALESCE(kind, '')) IN ('fa_standard')
    THEN 'fa_standard'
  WHEN lower(COALESCE(kind, '')) IN ('ic_course')
    THEN 'ic_course'
  WHEN lower(COALESCE(kind, '')) IN ('ic_exam')
    THEN 'ic_exam'
  WHEN lower(COALESCE(kind, '')) IN ('agent_exam')
    THEN 'agent_exam'
  ELSE 'agent_exam'
END
WHERE application_type IS NULL;

ALTER TABLE applications
  ALTER COLUMN application_type SET DEFAULT 'agent_exam',
  ALTER COLUMN application_type SET NOT NULL,
  ALTER COLUMN member_id DROP NOT NULL;

-- เพิ่มข้อจำกัดประเภทใบสมัคร หากยังไม่มี
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conrelid = 'applications'::regclass
      AND conname = 'applications_application_type_check'
  ) THEN
    ALTER TABLE applications
      ADD CONSTRAINT applications_application_type_check
      CHECK (application_type IN (
        'agent_exam',
        'fa_prime',
        'fa_standard',
        'ic_course',
        'ic_exam'
      ));
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS applications_applicant_idx
  ON applications(client_id, applicant_line_user_id);

COMMIT;
