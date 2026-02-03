-- Add script_status to projects table

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'project_script_status') THEN
    CREATE TYPE project_script_status AS ENUM ('not_parsed', 'parsed', 'failed');
  END IF;
END $$;

COMMENT ON TYPE project_script_status IS '剧本解析状态：not_parsed未解析、parsed解析成功、failed解析失败。';

ALTER TABLE projects
  ADD COLUMN IF NOT EXISTS script_status project_script_status NOT NULL DEFAULT 'not_parsed';

COMMENT ON COLUMN projects.script_status IS '剧本解析状态。';
