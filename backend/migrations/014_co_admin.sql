-- Co-admin ("ผู้ดูแลร่วม"): the owner can mark active members who may also open the team web page
-- (type "เข้าเว็บ" in the secretary OA). Only the owner can set or remove the flag.
-- The server also runs this statement at start-up (see EnsureSchema), so running it by hand is optional.

ALTER TABLE members ADD COLUMN IF NOT EXISTS is_admin boolean NOT NULL DEFAULT false;
