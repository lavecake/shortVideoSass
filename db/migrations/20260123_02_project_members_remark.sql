-- Migration: project_members.remark
-- Note: do NOT wrap this file in BEGIN/COMMIT; the migration runner handles transactions.

ALTER TABLE project_members
  ADD COLUMN IF NOT EXISTS remark text;

COMMENT ON COLUMN project_members.remark IS '成员备注（可选，如职位/说明）。';
