-- InspoFlow (MVP) PostgreSQL schema draft

CREATE EXTENSION IF NOT EXISTS pgcrypto;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'job_status') THEN
    CREATE TYPE job_status AS ENUM ('queued', 'running', 'succeeded', 'failed', 'canceled');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'setting_type') THEN
    CREATE TYPE setting_type AS ENUM ('character', 'scene', 'item');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'project_aspect_ratio') THEN
    CREATE TYPE project_aspect_ratio AS ENUM ('r9_16', 'r16_9', 'r3_4', 'r4_3', 'r1_1');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'asset_kind') THEN
    CREATE TYPE asset_kind AS ENUM (
      'project_cover',
      'user_avatar',
      'project_source_file',
      'setting_reference_image',
      'setting_image',
      'shot_uploaded_image',
      'shot_generated_image',
      'shot_generated_video',
      'export_bundle'
    );
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'setting_origin') THEN
    CREATE TYPE setting_origin AS ENUM ('parsed', 'manual');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'image_source') THEN
    CREATE TYPE image_source AS ENUM ('generated', 'uploaded', 'reference');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'shot_status') THEN
    CREATE TYPE shot_status AS ENUM ('not_started', 'in_progress', 'done');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'video_mode') THEN
    CREATE TYPE video_mode AS ENUM ('image_to_video', 'first_last_frame', 'other');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'model_type') THEN
    CREATE TYPE model_type AS ENUM ('image', 'video');
  END IF;
END $$;

-- Ensure enum value exists for older DBs that already created asset_kind.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_type WHERE typname = 'asset_kind') THEN
    IF NOT EXISTS (
      SELECT 1
      FROM pg_enum e
      JOIN pg_type t ON t.oid = e.enumtypid
      WHERE t.typname = 'asset_kind'
        AND e.enumlabel = 'user_avatar'
    ) THEN
      ALTER TYPE asset_kind ADD VALUE 'user_avatar';
    END IF;
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS users (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  phone_e164 text NOT NULL UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_login_at timestamptz,
  nickname text,
  avatar_asset_id uuid,
  password_hash text,
  credits_balance int NOT NULL DEFAULT 0
);

ALTER TABLE users
  ADD COLUMN IF NOT EXISTS nickname text;

ALTER TABLE users
  ADD COLUMN IF NOT EXISTS avatar_asset_id uuid;

ALTER TABLE users
  ADD COLUMN IF NOT EXISTS password_hash text;

ALTER TABLE users
  ADD COLUMN IF NOT EXISTS credits_balance int NOT NULL DEFAULT 0;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'users_credits_balance_nonneg_chk'
  ) THEN
    ALTER TABLE users
      ADD CONSTRAINT users_credits_balance_nonneg_chk
      CHECK (credits_balance >= 0);
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS credit_packages (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  credits int NOT NULL CHECK (credits > 0),
  price_yuan int NOT NULL CHECK (price_yuan > 0),
  sort_index int NOT NULL DEFAULT 0,
  is_active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (credits)
);

CREATE INDEX IF NOT EXISTS credit_packages_active_sort_idx
  ON credit_packages (is_active, sort_index);

-- Seed default credit packages (idempotent).
INSERT INTO credit_packages (credits, price_yuan, sort_index, is_active)
VALUES
  (500, 50, 10, true),
  (800, 80, 20, true),
  (1000, 100, 30, true),
  (2250, 225, 40, true),
  (5000, 500, 50, true),
  (8800, 880, 60, true)
ON CONFLICT (credits) DO UPDATE
SET
  price_yuan = EXCLUDED.price_yuan,
  sort_index = EXCLUDED.sort_index,
  is_active = EXCLUDED.is_active,
  updated_at = now();

CREATE TABLE IF NOT EXISTS credit_ledger (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind text NOT NULL,
  spend_type_code text,
  delta_credits int NOT NULL CHECK (delta_credits <> 0),
  idempotency_key text NOT NULL,
  memo text,
  metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (idempotency_key),
  CONSTRAINT credit_ledger_kind_chk CHECK (kind IN ('earn', 'spend', 'adjust')),
  CONSTRAINT credit_ledger_spend_type_chk CHECK (
    (kind = 'spend' AND spend_type_code IS NOT NULL AND char_length(btrim(spend_type_code)) > 0)
    OR
    (kind <> 'spend' AND spend_type_code IS NULL)
  )
);

CREATE INDEX IF NOT EXISTS credit_ledger_user_created_idx
  ON credit_ledger (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS credit_ledger_user_kind_created_idx
  ON credit_ledger (user_id, kind, created_at DESC);

CREATE INDEX IF NOT EXISTS credit_ledger_user_spend_type_created_idx
  ON credit_ledger (user_id, spend_type_code, created_at DESC)
  WHERE kind = 'spend';

CREATE TABLE IF NOT EXISTS auth_sms_codes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  phone_e164 text NOT NULL,
  purpose text NOT NULL DEFAULT 'login',
  code_hash text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  consumed_at timestamptz
);

CREATE INDEX IF NOT EXISTS auth_sms_codes_phone_created_idx
  ON auth_sms_codes (phone_e164, created_at DESC);

CREATE TABLE IF NOT EXISTS models (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  type model_type NOT NULL,
  provider text NOT NULL,
  code text NOT NULL,
  display_name text NOT NULL,
  token text,
  is_active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider, code)
);

ALTER TABLE models
  ADD COLUMN IF NOT EXISTS token text;

CREATE INDEX IF NOT EXISTS models_type_active_idx
  ON models (type, is_active);

CREATE TABLE IF NOT EXISTS assets (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  kind asset_kind NOT NULL,
  storage_key text NOT NULL UNIQUE,
  url text,
  filename text,
  mime_type text,
  bytes bigint,
  sha256 text,
  width int,
  height int,
  duration_ms int,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS assets_owner_kind_idx
  ON assets (owner_user_id, kind, created_at DESC);

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'users_avatar_asset_fk'
  ) THEN
    ALTER TABLE users
      ADD CONSTRAINT users_avatar_asset_fk
      FOREIGN KEY (avatar_asset_id) REFERENCES assets(id) ON DELETE SET NULL;
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS projects (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name text NOT NULL,
  cover_asset_id uuid REFERENCES assets(id) ON DELETE SET NULL,
  aspect_ratio project_aspect_ratio NOT NULL DEFAULT 'r9_16',
  style_code text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  CONSTRAINT projects_name_len_chk CHECK (char_length(name) <= 30)
);

CREATE INDEX IF NOT EXISTS projects_owner_updated_idx
  ON projects (owner_user_id, updated_at DESC);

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
  name text,
  remark text,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (project_id, user_id)
);

ALTER TABLE project_members
  ADD COLUMN IF NOT EXISTS name text;

ALTER TABLE project_members
  ADD COLUMN IF NOT EXISTS remark text;

CREATE INDEX IF NOT EXISTS project_members_user_created_idx
  ON project_members (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS project_members_project_role_idx
  ON project_members (project_id, role);

-- Bootstrap team membership for existing projects (idempotent).
INSERT INTO project_members (project_id, user_id, role, added_by_user_id, name)
SELECT p.id, p.owner_user_id, 'owner', p.owner_user_id, COALESCE(nullif(u.nickname, ''), u.phone_e164)
FROM projects p
JOIN users u ON u.id = p.owner_user_id
ON CONFLICT (project_id, user_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS project_source_files (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  asset_id uuid NOT NULL REFERENCES assets(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS project_source_files_project_created_idx
  ON project_source_files (project_id, created_at DESC);

CREATE TABLE IF NOT EXISTS project_parse_jobs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  status job_status NOT NULL DEFAULT 'queued',
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  finished_at timestamptz,
  error_message text
);

CREATE INDEX IF NOT EXISTS project_parse_jobs_project_created_idx
  ON project_parse_jobs (project_id, created_at DESC);

CREATE TABLE IF NOT EXISTS settings (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  type setting_type NOT NULL,
  name text NOT NULL,
  description text,
  origin setting_origin NOT NULL DEFAULT 'manual',
  generation_prompt text,
  preferred_model_id uuid REFERENCES models(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS settings_project_type_name_uniq_active
  ON settings (project_id, type, name)
  WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS settings_project_type_created_idx
  ON settings (project_id, type, created_at DESC);

CREATE TABLE IF NOT EXISTS setting_generation_jobs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  setting_id uuid NOT NULL REFERENCES settings(id) ON DELETE CASCADE,
  requested_by_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  status job_status NOT NULL DEFAULT 'queued',
  model_id uuid REFERENCES models(id) ON DELETE SET NULL,
  prompt text NOT NULL,
  output_count int NOT NULL DEFAULT 1 CHECK (output_count > 0),
  params jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  finished_at timestamptz,
  error_message text
);

CREATE INDEX IF NOT EXISTS setting_generation_jobs_setting_created_idx
  ON setting_generation_jobs (setting_id, created_at DESC);

CREATE TABLE IF NOT EXISTS setting_images (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  setting_id uuid NOT NULL REFERENCES settings(id) ON DELETE CASCADE,
  asset_id uuid NOT NULL REFERENCES assets(id) ON DELETE RESTRICT,
  source image_source NOT NULL,
  job_id uuid REFERENCES setting_generation_jobs(id) ON DELETE SET NULL,
  is_selected boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS setting_images_setting_created_idx
  ON setting_images (setting_id, created_at DESC);

CREATE INDEX IF NOT EXISTS setting_images_selected_idx
  ON setting_images (setting_id)
  WHERE is_selected = true;

CREATE TABLE IF NOT EXISTS episodes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  episode_no int NOT NULL CHECK (episode_no > 0),
  title text,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (project_id, episode_no)
);

CREATE INDEX IF NOT EXISTS episodes_project_no_idx
  ON episodes (project_id, episode_no);

CREATE TABLE IF NOT EXISTS shots (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  episode_id uuid NOT NULL REFERENCES episodes(id) ON DELETE CASCADE,
  sort_index int NOT NULL CHECK (sort_index > 0),
  shot_no int,
  description text,
  status shot_status NOT NULL DEFAULT 'not_started',
  scene_setting_id uuid REFERENCES settings(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (episode_id, sort_index)
);

CREATE INDEX IF NOT EXISTS shots_episode_sort_idx
  ON shots (episode_id, sort_index);

CREATE INDEX IF NOT EXISTS shots_episode_status_idx
  ON shots (episode_id, status);

CREATE TABLE IF NOT EXISTS shot_characters (
  shot_id uuid NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
  setting_id uuid NOT NULL REFERENCES settings(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (shot_id, setting_id)
);

CREATE TABLE IF NOT EXISTS shot_items (
  shot_id uuid NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
  setting_id uuid NOT NULL REFERENCES settings(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (shot_id, setting_id)
);

CREATE INDEX IF NOT EXISTS shot_characters_setting_idx
  ON shot_characters (setting_id);

CREATE INDEX IF NOT EXISTS shot_items_setting_idx
  ON shot_items (setting_id);

CREATE TABLE IF NOT EXISTS shot_image_jobs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  shot_id uuid NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
  requested_by_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  status job_status NOT NULL DEFAULT 'queued',
  model_id uuid REFERENCES models(id) ON DELETE SET NULL,
  prompt_original text NOT NULL,
  prompt_polished text,
  output_count int NOT NULL DEFAULT 1 CHECK (output_count > 0),
  params jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  finished_at timestamptz,
  error_message text
);

CREATE INDEX IF NOT EXISTS shot_image_jobs_shot_created_idx
  ON shot_image_jobs (shot_id, created_at DESC);

CREATE TABLE IF NOT EXISTS shot_images (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  shot_id uuid NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
  asset_id uuid NOT NULL REFERENCES assets(id) ON DELETE RESTRICT,
  source image_source NOT NULL,
  job_id uuid REFERENCES shot_image_jobs(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS shot_images_shot_created_idx
  ON shot_images (shot_id, created_at DESC);

CREATE TABLE IF NOT EXISTS shot_video_jobs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  shot_id uuid NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
  requested_by_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  status job_status NOT NULL DEFAULT 'queued',
  mode video_mode NOT NULL,
  model_id uuid REFERENCES models(id) ON DELETE SET NULL,
  duration_seconds int CHECK (duration_seconds > 0),
  first_frame_image_id uuid REFERENCES shot_images(id) ON DELETE SET NULL,
  last_frame_image_id uuid REFERENCES shot_images(id) ON DELETE SET NULL,
  params jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  finished_at timestamptz,
  error_message text
);

CREATE INDEX IF NOT EXISTS shot_video_jobs_shot_created_idx
  ON shot_video_jobs (shot_id, created_at DESC);

CREATE TABLE IF NOT EXISTS shot_videos (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  shot_id uuid NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
  asset_id uuid NOT NULL REFERENCES assets(id) ON DELETE RESTRICT,
  job_id uuid REFERENCES shot_video_jobs(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS shot_videos_shot_created_idx
  ON shot_videos (shot_id, created_at DESC);

ALTER TABLE shots
  ADD COLUMN IF NOT EXISTS adopted_video_id uuid;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'shots_adopted_video_fk'
  ) THEN
    ALTER TABLE shots
      ADD CONSTRAINT shots_adopted_video_fk
      FOREIGN KEY (adopted_video_id) REFERENCES shot_videos(id) ON DELETE SET NULL;
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS project_export_jobs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  requested_by_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  status job_status NOT NULL DEFAULT 'queued',
  params jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  finished_at timestamptz,
  error_message text,
  bundle_asset_id uuid REFERENCES assets(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS project_export_jobs_project_created_idx
  ON project_export_jobs (project_id, created_at DESC);

ALTER TABLE settings
  ADD COLUMN IF NOT EXISTS search_tsv tsvector
  GENERATED ALWAYS AS (
    to_tsvector('simple', coalesce(name, '') || ' ' || coalesce(description, ''))
  ) STORED;

CREATE INDEX IF NOT EXISTS settings_search_tsv_idx
  ON settings USING GIN (search_tsv);

ALTER TABLE shots
  ADD COLUMN IF NOT EXISTS search_tsv tsvector
  GENERATED ALWAYS AS (to_tsvector('simple', coalesce(description, ''))) STORED;

CREATE INDEX IF NOT EXISTS shots_search_tsv_idx
  ON shots USING GIN (search_tsv);

-- ---------------------------------------------------------------------------
-- Data dictionary (PostgreSQL comments)
-- ---------------------------------------------------------------------------

COMMENT ON TYPE job_status IS '异步任务状态：queued排队、running运行中、succeeded成功、failed失败、canceled取消。';
COMMENT ON TYPE setting_type IS '设定类型：character角色、scene场景、item物品/道具。';
COMMENT ON TYPE project_aspect_ratio IS '项目画面比例枚举：r9_16(9:16)、r16_9(16:9)、r3_4(3:4)、r4_3(4:3)、r1_1(1:1)。';
COMMENT ON TYPE asset_kind IS '素材类型枚举：封面/上传文件/设定图片/分镜图片/分镜视频/导出包等。';
COMMENT ON TYPE setting_origin IS '设定来源：parsed解析生成、manual手动创建。';
COMMENT ON TYPE image_source IS '图片来源：generated生成、uploaded上传、reference参考图。';
COMMENT ON TYPE project_member_role IS '项目成员角色：owner所有者、editor可编辑、viewer只读。';

COMMENT ON TABLE project_members IS '项目团队成员/协作权限表（一个项目可有多个成员）。';
COMMENT ON COLUMN project_members.project_id IS '项目 ID。';
COMMENT ON COLUMN project_members.user_id IS '成员用户 ID。';
COMMENT ON COLUMN project_members.role IS '成员角色/权限等级。';
COMMENT ON COLUMN project_members.added_by_user_id IS '添加该成员的操作者用户 ID（可为空）。';
COMMENT ON COLUMN project_members.name IS '成员名称（用于项目团队内展示；可与用户昵称不同）。';
COMMENT ON COLUMN project_members.remark IS '成员备注（可选，如职位/说明）。';
COMMENT ON TYPE shot_status IS '分镜制作状态：not_started未开始、in_progress制作中、done已完成。';
COMMENT ON TYPE video_mode IS '视频生成模式：image_to_video单图生成视频、first_last_frame首尾帧生成视频、other预留模式。';
COMMENT ON TYPE model_type IS '模型类型：image图片模型、video视频模型。';

COMMENT ON TABLE users IS '用户表（手机号登录，MVP 单租户：用户=资源所有者）。';
COMMENT ON COLUMN users.id IS '用户ID（UUID）。';
COMMENT ON COLUMN users.phone_e164 IS '手机号（建议存 E.164 格式，如 +8613800138000；前端展示 +86）。';
COMMENT ON COLUMN users.created_at IS '创建时间。';
COMMENT ON COLUMN users.last_login_at IS '最近一次登录时间。';
COMMENT ON COLUMN users.nickname IS '昵称（可选）。';
COMMENT ON COLUMN users.avatar_asset_id IS '头像素材ID（assets，可选）。';
COMMENT ON COLUMN users.password_hash IS '密码哈希（可选：若启用密码登录；建议存 Argon2/bcrypt 编码串）。';
COMMENT ON COLUMN users.credits_balance IS '积分余额快照（用于快速读取；变动明细以 credit_ledger 为准）。';

COMMENT ON TABLE auth_sms_codes IS '短信验证码记录（用于手机号登录；存 hash，支持过期与一次性消费）。';
COMMENT ON COLUMN auth_sms_codes.id IS '验证码记录ID（UUID）。';
COMMENT ON COLUMN auth_sms_codes.phone_e164 IS '接收验证码的手机号（E.164）。';
COMMENT ON COLUMN auth_sms_codes.purpose IS '验证码用途（MVP 默认 login；可扩展注册/找回等）。';
COMMENT ON COLUMN auth_sms_codes.code_hash IS '验证码哈希值（不要明文落库）。';
COMMENT ON COLUMN auth_sms_codes.created_at IS '发送/创建时间。';
COMMENT ON COLUMN auth_sms_codes.expires_at IS '过期时间。';
COMMENT ON COLUMN auth_sms_codes.consumed_at IS '被使用/消费时间（不为空表示已使用）。';

COMMENT ON TABLE models IS '模型配置表（图片/视频模型列表，供选择与记录溯源）。';
COMMENT ON COLUMN models.id IS '模型ID（UUID）。';
COMMENT ON COLUMN models.type IS '模型类型（image/video）。';
COMMENT ON COLUMN models.provider IS '模型提供方/平台标识（如 openai/aliyun/自研等）。';
COMMENT ON COLUMN models.code IS '模型内部代码/短名（与 provider 组成唯一键）。';
COMMENT ON COLUMN models.display_name IS '前端展示名称。';
COMMENT ON COLUMN models.token IS '模型调用 token/密钥（可选；建议使用密钥管理服务，避免明文落库）。';
COMMENT ON COLUMN models.is_active IS '是否可用（下线模型可置 false）。';
COMMENT ON COLUMN models.created_at IS '创建时间。';

COMMENT ON TABLE assets IS '统一素材表：记录上传/生成得到的文件元数据（实际文件建议在对象存储）。';
COMMENT ON COLUMN assets.id IS '素材ID（UUID）。';
COMMENT ON COLUMN assets.owner_user_id IS '素材所属用户（可为空：例如系统生成或导入）。';
COMMENT ON COLUMN assets.kind IS '素材业务类型（封面/设定图/分镜视频/导出包等）。';
COMMENT ON COLUMN assets.storage_key IS '对象存储 key（唯一）。';
COMMENT ON COLUMN assets.url IS '可访问 URL（可选：也可由 storage_key 生成）。';
COMMENT ON COLUMN assets.filename IS '原始文件名（上传时）。';
COMMENT ON COLUMN assets.mime_type IS 'MIME 类型（如 image/png、video/mp4）。';
COMMENT ON COLUMN assets.bytes IS '文件大小（字节）。';
COMMENT ON COLUMN assets.sha256 IS '内容哈希（可选，用于去重/校验）。';
COMMENT ON COLUMN assets.width IS '图片宽度（像素，可选）。';
COMMENT ON COLUMN assets.height IS '图片高度（像素，可选）。';
COMMENT ON COLUMN assets.duration_ms IS '视频/音频时长（毫秒，可选）。';
COMMENT ON COLUMN assets.created_at IS '入库时间。';

COMMENT ON TABLE projects IS '项目表（用户创建的创作项目）。';
COMMENT ON COLUMN projects.id IS '项目ID（UUID）。';
COMMENT ON COLUMN projects.owner_user_id IS '项目所属用户。';
COMMENT ON COLUMN projects.name IS '项目名称（<=30 字）。';
COMMENT ON COLUMN projects.cover_asset_id IS '封面图片素材ID（assets）。';
COMMENT ON COLUMN projects.aspect_ratio IS '画面比例（9:16 等）。';
COMMENT ON COLUMN projects.style_code IS '画面风格代码（先用 code 承接）。';
COMMENT ON COLUMN projects.created_at IS '创建时间。';
COMMENT ON COLUMN projects.updated_at IS '更新时间（应用侧维护）。';
COMMENT ON COLUMN projects.deleted_at IS '软删除时间（不为空视为已删除）。';

COMMENT ON TABLE project_source_files IS '项目上传的剧本/小说源文件列表（支持多文件）。';
COMMENT ON COLUMN project_source_files.id IS '记录ID（UUID）。';
COMMENT ON COLUMN project_source_files.project_id IS '所属项目。';
COMMENT ON COLUMN project_source_files.asset_id IS '对应上传文件素材（assets.kind=project_source_file）。';
COMMENT ON COLUMN project_source_files.created_at IS '上传记录创建时间。';

COMMENT ON TABLE project_parse_jobs IS '项目内容解析任务（从上传源文件解析出剧集/分镜/设定等）。';
COMMENT ON COLUMN project_parse_jobs.id IS '解析任务ID（UUID）。';
COMMENT ON COLUMN project_parse_jobs.project_id IS '所属项目。';
COMMENT ON COLUMN project_parse_jobs.status IS '任务状态。';
COMMENT ON COLUMN project_parse_jobs.created_at IS '创建时间。';
COMMENT ON COLUMN project_parse_jobs.started_at IS '开始时间。';
COMMENT ON COLUMN project_parse_jobs.finished_at IS '结束时间。';
COMMENT ON COLUMN project_parse_jobs.error_message IS '失败原因（可选）。';

COMMENT ON TABLE settings IS '设定表（角色/场景/道具统一存放，通过 type 区分）。';
COMMENT ON COLUMN settings.id IS '设定ID（UUID）。';
COMMENT ON COLUMN settings.project_id IS '所属项目。';
COMMENT ON COLUMN settings.type IS '设定类型（角色/场景/物品）。';
COMMENT ON COLUMN settings.name IS '设定名称。';
COMMENT ON COLUMN settings.description IS '设定描述/备注（可选）。';
COMMENT ON COLUMN settings.origin IS '设定来源（解析生成/手动）。';
COMMENT ON COLUMN settings.generation_prompt IS '用于生成图片的提示词（可选）。';
COMMENT ON COLUMN settings.preferred_model_id IS '偏好模型（可选，供默认选择）。';
COMMENT ON COLUMN settings.created_at IS '创建时间。';
COMMENT ON COLUMN settings.updated_at IS '更新时间（应用侧维护）。';
COMMENT ON COLUMN settings.deleted_at IS '软删除时间。';
COMMENT ON COLUMN settings.search_tsv IS '全文检索向量（由 name/description 生成，GIN 索引）。';

COMMENT ON TABLE setting_generation_jobs IS '设定图片生成任务（记录一次生成请求的参数与状态）。';
COMMENT ON COLUMN setting_generation_jobs.id IS '任务ID（UUID）。';
COMMENT ON COLUMN setting_generation_jobs.setting_id IS '目标设定ID。';
COMMENT ON COLUMN setting_generation_jobs.requested_by_user_id IS '发起用户（可选）。';
COMMENT ON COLUMN setting_generation_jobs.status IS '任务状态。';
COMMENT ON COLUMN setting_generation_jobs.model_id IS '使用的模型。';
COMMENT ON COLUMN setting_generation_jobs.prompt IS '实际用于生成的提示词。';
COMMENT ON COLUMN setting_generation_jobs.output_count IS '生成数量。';
COMMENT ON COLUMN setting_generation_jobs.params IS '生成参数（JSON，如尺寸/seed/强度等）。';
COMMENT ON COLUMN setting_generation_jobs.created_at IS '创建时间。';
COMMENT ON COLUMN setting_generation_jobs.started_at IS '开始时间。';
COMMENT ON COLUMN setting_generation_jobs.finished_at IS '结束时间。';
COMMENT ON COLUMN setting_generation_jobs.error_message IS '失败原因（可选）。';

COMMENT ON TABLE setting_images IS '设定图片产物（上传/参考/生成得到的图片列表）。';
COMMENT ON COLUMN setting_images.id IS '记录ID（UUID）。';
COMMENT ON COLUMN setting_images.setting_id IS '所属设定。';
COMMENT ON COLUMN setting_images.asset_id IS '图片素材（assets）。';
COMMENT ON COLUMN setting_images.source IS '图片来源（生成/上传/参考）。';
COMMENT ON COLUMN setting_images.job_id IS '对应生成任务（source=generated 时通常有值）。';
COMMENT ON COLUMN setting_images.is_selected IS '是否被“采用”为该设定的最终图片。';
COMMENT ON COLUMN setting_images.created_at IS '创建时间。';

COMMENT ON TABLE episodes IS '剧集表（解析结果/手动维护；一个项目可包含多个剧集）。';
COMMENT ON COLUMN episodes.id IS '剧集ID（UUID）。';
COMMENT ON COLUMN episodes.project_id IS '所属项目。';
COMMENT ON COLUMN episodes.episode_no IS '剧集序号（从 1 开始）。';
COMMENT ON COLUMN episodes.title IS '剧集标题（可选）。';
COMMENT ON COLUMN episodes.created_at IS '创建时间。';

COMMENT ON TABLE shots IS '分镜/镜头表（一个剧集下有多个镜头，可拖拽排序与插入）。';
COMMENT ON COLUMN shots.id IS '镜头ID（UUID）。';
COMMENT ON COLUMN shots.episode_id IS '所属剧集。';
COMMENT ON COLUMN shots.sort_index IS '排序序号（用于拖拽排序；episode 内唯一）。';
COMMENT ON COLUMN shots.shot_no IS '镜头号（可选：展示用/解析用）。';
COMMENT ON COLUMN shots.description IS '分镜描述（解析生成/手动编辑）。';
COMMENT ON COLUMN shots.status IS '制作状态（未开始/制作中/已完成）。';
COMMENT ON COLUMN shots.scene_setting_id IS '场景设定ID（settings.type=scene，应用侧保证）。';
COMMENT ON COLUMN shots.created_at IS '创建时间。';
COMMENT ON COLUMN shots.updated_at IS '更新时间（应用侧维护）。';
COMMENT ON COLUMN shots.adopted_video_id IS '已采用的视频ID（shot_videos）。';
COMMENT ON COLUMN shots.search_tsv IS '全文检索向量（由 description 生成，GIN 索引）。';

COMMENT ON TABLE shot_characters IS '镜头-角色关联表（某个镜头出场的角色列表）。';
COMMENT ON COLUMN shot_characters.shot_id IS '镜头ID。';
COMMENT ON COLUMN shot_characters.setting_id IS '角色设定ID（settings.type=character，应用侧保证）。';
COMMENT ON COLUMN shot_characters.created_at IS '创建时间。';

COMMENT ON TABLE shot_items IS '镜头-物品/道具关联表（某个镜头出场的物品列表）。';
COMMENT ON COLUMN shot_items.shot_id IS '镜头ID。';
COMMENT ON COLUMN shot_items.setting_id IS '物品设定ID（settings.type=item，应用侧保证）。';
COMMENT ON COLUMN shot_items.created_at IS '创建时间。';

COMMENT ON TABLE shot_image_jobs IS '分镜图片生成任务（镜头级图片生成请求记录）。';
COMMENT ON COLUMN shot_image_jobs.id IS '任务ID（UUID）。';
COMMENT ON COLUMN shot_image_jobs.shot_id IS '所属镜头。';
COMMENT ON COLUMN shot_image_jobs.requested_by_user_id IS '发起用户（可选）。';
COMMENT ON COLUMN shot_image_jobs.status IS '任务状态。';
COMMENT ON COLUMN shot_image_jobs.model_id IS '使用的图片模型。';
COMMENT ON COLUMN shot_image_jobs.prompt_original IS '用户输入的原始提示词。';
COMMENT ON COLUMN shot_image_jobs.prompt_polished IS '提示词润色后的结果（可选）。';
COMMENT ON COLUMN shot_image_jobs.output_count IS '生成数量。';
COMMENT ON COLUMN shot_image_jobs.params IS '生成参数（JSON）。';
COMMENT ON COLUMN shot_image_jobs.created_at IS '创建时间。';
COMMENT ON COLUMN shot_image_jobs.started_at IS '开始时间。';
COMMENT ON COLUMN shot_image_jobs.finished_at IS '结束时间。';
COMMENT ON COLUMN shot_image_jobs.error_message IS '失败原因（可选）。';

COMMENT ON TABLE shot_images IS '镜头图片列表（上传/生成的图片都在此表，产物指向 assets）。';
COMMENT ON COLUMN shot_images.id IS '记录ID（UUID）。';
COMMENT ON COLUMN shot_images.shot_id IS '所属镜头。';
COMMENT ON COLUMN shot_images.asset_id IS '图片素材（assets）。';
COMMENT ON COLUMN shot_images.source IS '图片来源（生成/上传/参考）。';
COMMENT ON COLUMN shot_images.job_id IS '对应图片生成任务（可选）。';
COMMENT ON COLUMN shot_images.created_at IS '创建时间。';

COMMENT ON TABLE shot_video_jobs IS '镜头视频生成任务（记录生成模式、首尾帧选择、参数与状态）。';
COMMENT ON COLUMN shot_video_jobs.id IS '任务ID（UUID）。';
COMMENT ON COLUMN shot_video_jobs.shot_id IS '所属镜头。';
COMMENT ON COLUMN shot_video_jobs.requested_by_user_id IS '发起用户（可选）。';
COMMENT ON COLUMN shot_video_jobs.status IS '任务状态。';
COMMENT ON COLUMN shot_video_jobs.mode IS '生成模式（单图/首尾帧/预留）。';
COMMENT ON COLUMN shot_video_jobs.model_id IS '使用的视频模型。';
COMMENT ON COLUMN shot_video_jobs.duration_seconds IS '视频时长（秒，可选：由模型或参数决定）。';
COMMENT ON COLUMN shot_video_jobs.first_frame_image_id IS '首帧图片（shot_images）。';
COMMENT ON COLUMN shot_video_jobs.last_frame_image_id IS '尾帧图片（shot_images，可选，首尾帧模式使用）。';
COMMENT ON COLUMN shot_video_jobs.params IS '生成参数（JSON）。';
COMMENT ON COLUMN shot_video_jobs.created_at IS '创建时间。';
COMMENT ON COLUMN shot_video_jobs.started_at IS '开始时间。';
COMMENT ON COLUMN shot_video_jobs.finished_at IS '结束时间。';
COMMENT ON COLUMN shot_video_jobs.error_message IS '失败原因（可选）。';

COMMENT ON TABLE shot_videos IS '镜头视频产物列表（生成得到的视频，指向 assets）。';
COMMENT ON COLUMN shot_videos.id IS '记录ID（UUID）。';
COMMENT ON COLUMN shot_videos.shot_id IS '所属镜头。';
COMMENT ON COLUMN shot_videos.asset_id IS '视频素材（assets）。';
COMMENT ON COLUMN shot_videos.job_id IS '对应视频生成任务（可选）。';
COMMENT ON COLUMN shot_videos.created_at IS '创建时间。';

COMMENT ON TABLE project_export_jobs IS '项目素材包导出任务（将项目相关图片/视频按规范打包导出）。';
COMMENT ON COLUMN project_export_jobs.id IS '导出任务ID（UUID）。';
COMMENT ON COLUMN project_export_jobs.project_id IS '所属项目。';
COMMENT ON COLUMN project_export_jobs.requested_by_user_id IS '发起用户（可选）。';
COMMENT ON COLUMN project_export_jobs.status IS '任务状态。';
COMMENT ON COLUMN project_export_jobs.params IS '导出参数（JSON：包含格式/清单/路径规则等）。';
COMMENT ON COLUMN project_export_jobs.created_at IS '创建时间。';
COMMENT ON COLUMN project_export_jobs.started_at IS '开始时间。';
COMMENT ON COLUMN project_export_jobs.finished_at IS '结束时间。';
COMMENT ON COLUMN project_export_jobs.error_message IS '失败原因（可选）。';
COMMENT ON COLUMN project_export_jobs.bundle_asset_id IS '导出包素材ID（assets.kind=export_bundle）。';

COMMENT ON TABLE credit_packages IS '积分充值套餐（用于客户端展示、下单与计费映射）。';
COMMENT ON COLUMN credit_packages.id IS '套餐ID（UUID）。';
COMMENT ON COLUMN credit_packages.credits IS '积分数量（正整数；全局唯一）。';
COMMENT ON COLUMN credit_packages.price_yuan IS '售价（人民币：元；整数）。';
COMMENT ON COLUMN credit_packages.sort_index IS '排序（数值越小越靠前）。';
COMMENT ON COLUMN credit_packages.is_active IS '是否上架/可购买。';
COMMENT ON COLUMN credit_packages.created_at IS '创建时间。';
COMMENT ON COLUMN credit_packages.updated_at IS '更新时间（变更/同步时更新）。';

COMMENT ON TABLE credit_ledger IS '积分变动流水/账本：每一笔积分加减都写入一条记录，用于明细与对账。';
COMMENT ON COLUMN credit_ledger.id IS '流水ID（UUID）。';
COMMENT ON COLUMN credit_ledger.user_id IS '用户ID。';
COMMENT ON COLUMN credit_ledger.kind IS '变动类别：earn入账、spend扣费、adjust人工调整/补偿等。';
COMMENT ON COLUMN credit_ledger.spend_type_code IS '扣费类型代码（仅 kind=spend 时填写；与 config 映射展示/定价）。';
COMMENT ON COLUMN credit_ledger.delta_credits IS '积分变化量（正数入账/调整，负数扣费；不可为 0）。';
COMMENT ON COLUMN credit_ledger.idempotency_key IS '幂等键（防止重复记账；建议全局唯一）。';
COMMENT ON COLUMN credit_ledger.memo IS '备注（可选，如客服原因/活动说明）。';
COMMENT ON COLUMN credit_ledger.metadata IS '扩展元数据（JSON：如定价版本/来源渠道/请求信息等）。';
COMMENT ON COLUMN credit_ledger.created_at IS '创建时间。';
