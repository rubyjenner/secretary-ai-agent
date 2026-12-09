-- Payment settings (editable by the platform admin) and customer payment slips.
-- Slip images are kept only until the team decides; the image column is cleared after that.

CREATE TABLE settings (
  key        text PRIMARY KEY,
  value      text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE payment_slips (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id    uuid NOT NULL REFERENCES clients(id),
  image        bytea,                    -- NULL once reviewed
  content_type text NOT NULL,
  status       text NOT NULL DEFAULT 'submitted' CHECK (status IN ('submitted','accepted','rejected')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  reviewed_at  timestamptz
);
CREATE INDEX payment_slips_client_idx ON payment_slips (client_id, created_at DESC);
