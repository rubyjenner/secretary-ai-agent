-- Moment the owner of a team last changed. A web session opened before this moment is no longer valid.
ALTER TABLE clients ADD COLUMN IF NOT EXISTS owner_changed_at timestamptz;
