-- A customer who sends a slip moves on to the next step at once; the team checks the slip afterwards.
-- 'verifying' = slip received, amount not confirmed yet.
ALTER TABLE payments DROP CONSTRAINT IF EXISTS payments_status_check;
ALTER TABLE payments ADD CONSTRAINT payments_status_check
  CHECK (status IN ('pending','verifying','paid','failed','refunded'));
