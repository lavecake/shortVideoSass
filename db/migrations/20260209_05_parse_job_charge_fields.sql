ALTER TABLE project_parse_jobs
  ADD COLUMN IF NOT EXISTS charged_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS charged_credits int;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'project_parse_jobs_charged_credits_nonneg_chk'
  ) THEN
    ALTER TABLE project_parse_jobs
      ADD CONSTRAINT project_parse_jobs_charged_credits_nonneg_chk
      CHECK (charged_credits IS NULL OR charged_credits >= 0);
  END IF;
END $$;

COMMENT ON COLUMN project_parse_jobs.charged_user_id IS 'Which user paid credits for this job (optional).';
COMMENT ON COLUMN project_parse_jobs.charged_credits IS 'How many credits were charged for this job (optional).';

