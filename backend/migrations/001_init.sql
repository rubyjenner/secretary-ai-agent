-- Secretary AI Agent: initial schema (DRAFT, adjust after partner confirms)
-- Every client-owned table carries client_id; every query must filter by it.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ---------- platform side (OA #1 storefront) ----------
CREATE TABLE clients (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name        text NOT NULL,
  package     text,                       -- TODO: package/pricing from partner
  status      text NOT NULL DEFAULT 'received'
              CHECK (status IN ('received','awaiting_payment','paid','creating_oa','ready','rejected','cancelled')),
  owner_line_user_id text,                -- the manager who requested the service
  owner_name  text,
  owner_email text,
  expected_members int,
  consent_at  timestamptz,
  consent_version text,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE payments (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id   uuid NOT NULL REFERENCES clients(id),
  amount_satang bigint NOT NULL,
  method      text,                       -- TODO: PromptPay QR / gateway
  status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','paid','failed','refunded')),
  reference   text,
  paid_at     timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- One row per LINE OA. kind='storefront' is OA #1 (client_id NULL).
-- kind='client' is a client's own secretary OA. All under ONE LINE Provider.
CREATE TABLE line_channels (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind               text NOT NULL CHECK (kind IN ('storefront','client')),
  client_id          uuid REFERENCES clients(id),
  channel_id         text NOT NULL UNIQUE,
  channel_secret_enc text NOT NULL,       -- encrypted, see internal/secrets
  access_token_enc   text NOT NULL,       -- encrypted
  basic_id           text,                -- @xxxx, used for the add-friend link
  active             boolean NOT NULL DEFAULT true,
  created_at         timestamptz NOT NULL DEFAULT now(),
  CHECK ((kind = 'storefront') = (client_id IS NULL))
);

CREATE TABLE platform_admins (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email         text NOT NULL UNIQUE,
  password_hash text NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now()
);

-- ---------- client side (secretary OA) ----------
CREATE TABLE client_admins (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id     uuid NOT NULL REFERENCES clients(id),
  line_user_id  text,
  email         text,
  created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE teams (
  id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id),
  name      text NOT NULL
);

CREATE TABLE members (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id    uuid NOT NULL REFERENCES clients(id),
  team_id      uuid REFERENCES teams(id),
  line_user_id text NOT NULL,
  name         text,
  position     text,
  work_email   text,
  status       text NOT NULL DEFAULT 'active' CHECK (status IN ('pending','active','disabled')),
  consent_at   timestamptz,
  consent_version text,
  UNIQUE (client_id, line_user_id)
);

CREATE TABLE invites (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id  uuid NOT NULL REFERENCES clients(id),
  team_id    uuid REFERENCES teams(id),
  code       text NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  used_by    uuid REFERENCES members(id)
);

CREATE TABLE qa_items (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id  uuid NOT NULL REFERENCES clients(id),
  question   text NOT NULL,
  answer     text NOT NULL,
  category   text NOT NULL DEFAULT '',
  keywords   text[] NOT NULL DEFAULT '{}',   -- "คำที่คนมักพิมพ์"
  team_ids   uuid[],                          -- NULL = visible to every team
  status     text NOT NULL DEFAULT 'active' CHECK (status IN ('active','paused')),
  updated_by uuid,
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX qa_items_client_idx ON qa_items (client_id);

CREATE TABLE qa_unanswered (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id  uuid NOT NULL REFERENCES clients(id),
  member_id  uuid REFERENCES members(id),
  text       text NOT NULL,
  resolved   boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- Menu tables (a-f). Columns are placeholders until the partner answers.
CREATE TABLE campaigns (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id),
  name text NOT NULL, starts_on date, ends_on date, detail text,
  status text NOT NULL DEFAULT 'active'
);
CREATE TABLE trainings (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id),
  title text NOT NULL, starts_at timestamptz, seats int
);
CREATE TABLE training_registrations (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id),
  training_id uuid NOT NULL REFERENCES trainings(id),
  member_id uuid NOT NULL REFERENCES members(id),
  status text NOT NULL DEFAULT 'registered'
);
CREATE TABLE applications (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id),
  member_id uuid NOT NULL REFERENCES members(id),
  kind text,                                  -- TODO: what is an "Application"? (ask partner)
  status text NOT NULL DEFAULT 'received'
          CHECK (status IN ('received','reviewing','approved','rejected')),
  reason text,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE appointments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id),
  member_id uuid NOT NULL REFERENCES members(id),
  starts_at timestamptz NOT NULL, ends_at timestamptz,
  status text NOT NULL DEFAULT 'booked'
);
CREATE TABLE documents (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id),
  title text NOT NULL, category text, version int NOT NULL DEFAULT 1,
  storage_path text, team_ids uuid[]
);

CREATE TABLE audit_log (
  id         bigserial PRIMARY KEY,
  client_id  uuid REFERENCES clients(id),     -- NULL for platform-level actions
  actor      text NOT NULL,
  action     text NOT NULL,
  target     text,
  at         timestamptz NOT NULL DEFAULT now()
);

-- ---------- dev seed (mock data only) ----------
INSERT INTO clients (id, name, status, owner_name) VALUES
  ('11111111-1111-1111-1111-111111111111', 'ลูกค้าตัวอย่าง', 'ready', 'คุณตัวอย่าง (mock)');
INSERT INTO qa_items (client_id, question, answer, category, keywords) VALUES
  ('11111111-1111-1111-1111-111111111111', 'ลางานต้องแจ้งล่วงหน้ากี่วัน', 'ตัวอย่างคำตอบ (ข้อมูลจำลอง)', 'ลางาน', ARRAY['ลา','ลาป่วย','ลากิจ']);
