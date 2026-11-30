-- "ติดต่อทีมงาน" as a conversation: every message of a case (from the user or the team).
-- A case (support_messages row) stays 'open' until the team closes it; while it is open,
-- anything the user types in the storefront chat is added to it.
-- Existing databases do not run new files by themselves: run this once by hand.

CREATE TABLE support_events (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  support_id uuid NOT NULL REFERENCES support_messages(id) ON DELETE CASCADE,
  sender     text NOT NULL CHECK (sender IN ('user','team')),
  text       text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX support_events_case_idx ON support_events (support_id, created_at);

-- Carry over what already exists.
INSERT INTO support_events (support_id, sender, text, created_at)
  SELECT id, 'user', text, created_at FROM support_messages;
INSERT INTO support_events (support_id, sender, text, created_at)
  SELECT id, 'team', reply_text, closed_at FROM support_messages WHERE reply_text IS NOT NULL;
