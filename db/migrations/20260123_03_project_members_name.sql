-- Migration: project_members.name
-- Note: do NOT wrap this file in BEGIN/COMMIT; the migration runner handles transactions.

ALTER TABLE project_members
  ADD COLUMN IF NOT EXISTS name text;

-- Backfill existing rows for better UX.
UPDATE project_members pm
SET name = COALESCE(nullif(u.nickname, ''), u.phone_e164)
FROM users u
WHERE u.id = pm.user_id
  AND COALESCE(pm.name, '') = '';

COMMENT ON COLUMN project_members.name IS '成员名称（用于项目团队内展示；可与用户昵称不同）。';
