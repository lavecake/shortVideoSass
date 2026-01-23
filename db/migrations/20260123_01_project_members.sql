-- Migration: project team members & roles
-- Note: do NOT wrap this file in BEGIN/COMMIT; the migration runner handles transactions.

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'project_member_role') THEN
    CREATE TYPE project_member_role AS ENUM ('owner', 'editor', 'viewer');
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS project_members (
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role project_member_role NOT NULL DEFAULT 'editor',
  added_by_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (project_id, user_id)
);

CREATE INDEX IF NOT EXISTS project_members_user_created_idx
  ON project_members (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS project_members_project_role_idx
  ON project_members (project_id, role);

-- Bootstrap team membership for existing projects (idempotent).
INSERT INTO project_members (project_id, user_id, role, added_by_user_id)
SELECT p.id, p.owner_user_id, 'owner', p.owner_user_id
FROM projects p
ON CONFLICT (project_id, user_id) DO NOTHING;

COMMENT ON TYPE project_member_role IS '项目成员角色：owner所有者、editor可编辑、viewer只读。';
COMMENT ON TABLE project_members IS '项目团队成员/协作权限表（一个项目可有多个成员）。';
COMMENT ON COLUMN project_members.project_id IS '项目 ID。';
COMMENT ON COLUMN project_members.user_id IS '成员用户 ID。';
COMMENT ON COLUMN project_members.role IS '成员角色/权限等级。';
COMMENT ON COLUMN project_members.added_by_user_id IS '添加该成员的操作者用户 ID（可为空）。';
