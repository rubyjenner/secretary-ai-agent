-- One-time web login links for a client's owner. The owner types "เข้าเว็บ" in the client's
-- secretary OA; the bot replies with a link that works once and expires in 10 minutes.
-- Only a hash of the token is stored, so a database leak does not leak working links.
-- Existing databases do not run new files by themselves: run this once by hand.

CREATE TABLE login_links (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id    uuid NOT NULL REFERENCES clients(id),
  line_user_id text NOT NULL,                 -- the owner who asked for the link
  token_hash   text NOT NULL UNIQUE,          -- sha256 (hex) of the token in the link
  expires_at   timestamptz NOT NULL,
  used_at      timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX login_links_user_idx ON login_links (client_id, line_user_id, created_at DESC);
