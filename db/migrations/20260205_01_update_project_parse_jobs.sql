-- Up
ALTER TABLE project_parse_jobs
  ADD COLUMN IF NOT EXISTS script_url text,
  ADD COLUMN IF NOT EXISTS episode_no int,
  ADD COLUMN IF NOT EXISTS style_code text,
  ADD COLUMN IF NOT EXISTS updated_at timestamptz DEFAULT now();

COMMENT ON COLUMN project_parse_jobs.script_url IS 'Script file URL';
COMMENT ON COLUMN project_parse_jobs.episode_no IS 'Episode number';
COMMENT ON COLUMN project_parse_jobs.style_code IS 'Style code (e.g. anime)';

-- Down
ALTER TABLE project_parse_jobs
  DROP COLUMN IF EXISTS script_url,
  DROP COLUMN IF EXISTS episode_no,
  DROP COLUMN IF EXISTS style_code,
  DROP COLUMN IF EXISTS updated_at;
