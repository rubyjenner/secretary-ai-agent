-- When a team ended the service (so it can be listed and reopened; plain 'cancelled' also means "cancelled before paying").
ALTER TABLE clients ADD COLUMN IF NOT EXISTS ended_at timestamptz;
