-- Secretary menus: campaigns, training and application tracking.
CREATE TABLE sales_campaigns (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  url text NOT NULL DEFAULT '',
  starts_at timestamptz,
  ends_at timestamptz,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','paused')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sales_campaigns_client_idx ON sales_campaigns(client_id, updated_at DESC);

CREATE TABLE training_items (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  url text NOT NULL DEFAULT '',
  starts_at timestamptz,
  ends_at timestamptz,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','paused')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX training_items_client_idx ON training_items(client_id, updated_at DESC);

CREATE TABLE applications (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
  applicant_line_user_id text NOT NULL,
  applicant_name text NOT NULL DEFAULT '',
  application_type text NOT NULL CHECK (application_type IN ('agent_exam','fa_prime','fa_standard','ic_course','ic_exam')),
  status text NOT NULL DEFAULT 'received' CHECK (status IN ('received','reviewing','approved','rejected')),
  reviewer_line_user_id text,
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX applications_client_idx ON applications(client_id, created_at DESC);
CREATE INDEX applications_applicant_idx ON applications(client_id, applicant_line_user_id);

-- Appointment slots and events. A leader slot accepts one active booking; team events
-- can accept multiple registrations (optionally capped by capacity).
CREATE TABLE appointment_events (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
  event_code text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('leader_slot','team_event')),
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  url text NOT NULL DEFAULT '',
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL,
  capacity integer,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_at > starts_at),
  CHECK (capacity IS NULL OR capacity > 0),
  UNIQUE(client_id,event_code)
);
CREATE INDEX appointment_events_client_idx ON appointment_events(client_id, starts_at);
CREATE TABLE appointment_rsvps (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id uuid NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
  event_id uuid NOT NULL REFERENCES appointment_events(id) ON DELETE CASCADE,
  line_user_id text NOT NULL,
  applicant_name text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'registered' CHECK (status IN ('registered','cancelled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(event_id,line_user_id)
);
CREATE INDEX appointment_rsvps_event_idx ON appointment_rsvps(event_id,status);
