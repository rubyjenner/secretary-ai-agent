-- A team created by staff has no owner. Staff make a one-time code; whoever sends it to the team's
-- secretary OA becomes the owner.
ALTER TABLE clients ADD COLUMN IF NOT EXISTS owner_claim_code text;
ALTER TABLE clients ADD COLUMN IF NOT EXISTS owner_claim_expires timestamptz;
