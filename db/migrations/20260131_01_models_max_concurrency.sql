-- Migration: models.max_concurrency (gateway worker concurrency)
-- Note: do NOT wrap this file in BEGIN/COMMIT; the migration runner handles transactions.

ALTER TABLE models
  ADD COLUMN IF NOT EXISTS max_concurrency int;

UPDATE models
SET max_concurrency = 1
WHERE max_concurrency IS NULL;

ALTER TABLE models
  ALTER COLUMN max_concurrency SET DEFAULT 1;

ALTER TABLE models
  ALTER COLUMN max_concurrency SET NOT NULL;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'models_max_concurrency_positive_chk'
  ) THEN
    ALTER TABLE models
      ADD CONSTRAINT models_max_concurrency_positive_chk
      CHECK (max_concurrency > 0);
  END IF;
END $$;

