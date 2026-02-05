ALTER TABLE project_parse_jobs DROP COLUMN IF EXISTS episode_no;
ALTER TABLE project_parse_jobs ADD COLUMN IF NOT EXISTS episode_id uuid;
COMMENT ON COLUMN project_parse_jobs.episode_id IS 'Target Episode ID';
