-- "ติดต่อทีมงาน": messages from the storefront bot for the team to answer,
-- and a tiny per-user state so the bot knows the next message is for the team.

CREATE TABLE support_messages (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  line_user_id text NOT NULL,
  client_id    uuid REFERENCES clients(id),   -- the requester's latest request, if their LINE is linked
  text         text NOT NULL,
  status       text NOT NULL DEFAULT 'open' CHECK (status IN ('open','closed')),
  reply_text   text,
  created_at   timestamptz NOT NULL DEFAULT now(),
  closed_at    timestamptz
);
CREATE INDEX support_messages_status_idx ON support_messages (status, created_at DESC);

CREATE TABLE storefront_state (
  line_user_id text PRIMARY KEY,
  mode         text NOT NULL,
  expires_at   timestamptz NOT NULL
);
