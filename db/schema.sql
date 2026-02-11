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

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'shot_image_status') THEN
    CREATE TYPE shot_image_status AS ENUM ('succeeded', 'failed');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'shot_video_status') THEN
    CREATE TYPE shot_video_status AS ENUM ('succeeded', 'failed');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'shot_status') THEN
    CREATE TYPE shot_status AS ENUM ('not_started', 'in_progress', 'done');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'video_mode') THEN
    CREATE TYPE video_mode AS ENUM ('image_to_video', 'first_last_frame', 'other');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'model_type') THEN
    CREATE TYPE model_type AS ENUM ('images', 'videos');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'payment_provider') THEN
    CREATE TYPE payment_provider AS ENUM ('alipay');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'payment_order_status') THEN
    CREATE TYPE payment_order_status AS ENUM (
      'created',
      'paying',
      'succeeded',
      'closed',
      'failed',
      'refunded'
    );
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'payment_refund_status') THEN
    CREATE TYPE payment_refund_status AS ENUM ('requested', 'succeeded', 'failed', 'canceled');
  END IF;
END $$;

-- Backward-compatible migration: rename old enum labels (image/video) -> (images/videos).
-- Note: Some older DBs may have the original labels created from previous schema versions.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_type WHERE typname = 'model_type') THEN
    IF EXISTS (
      SELECT 1
      FROM pg_enum e
      JOIN pg_type t ON t.oid = e.enumtypid
      WHERE t.typname = 'model_type' AND e.enumlabel = 'image'
    ) AND NOT EXISTS (
      SELECT 1
      FROM pg_enum e
      JOIN pg_type t ON t.oid = e.enumtypid
      WHERE t.typname = 'model_type' AND e.enumlabel = 'images'
    ) THEN
      ALTER TYPE model_type RENAME VALUE 'image' TO 'images';
    END IF;

    IF EXISTS (
      SELECT 1
      FROM pg_enum e
      JOIN pg_type t ON t.oid = e.enumtypid
      WHERE t.typname = 'model_type' AND e.enumlabel = 'video'
    ) AND NOT EXISTS (
      SELECT 1
      FROM pg_enum e
      JOIN pg_type t ON t.oid = e.enumtypid
      WHERE t.typname = 'model_type' AND e.enumlabel = 'videos'
    ) THEN
      ALTER TYPE model_type RENAME VALUE 'video' TO 'videos';
    END IF;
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

CREATE TABLE IF NOT EXISTS payment_orders (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider payment_provider NOT NULL DEFAULT 'alipay'::payment_provider,
  status payment_order_status NOT NULL DEFAULT 'created'::payment_order_status,
  credit_package_id uuid NOT NULL REFERENCES credit_packages(id) ON DELETE RESTRICT,
  out_trade_no text NOT NULL,
  amount_fen int NOT NULL CHECK (amount_fen > 0),
  currency text NOT NULL DEFAULT 'CNY',
  subject text NOT NULL,
  body text,
  client_ip inet,
  user_agent text,
  return_url text,
  notify_url text,
  provider_trade_no text,
  provider_buyer_id text,
  provider_seller_id text,
  provider_app_id text,
  provider_request jsonb NOT NULL DEFAULT '{}'::jsonb,
  provider_response jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz,
  paid_at timestamptz,
  closed_at timestamptz,
  UNIQUE (out_trade_no)
);

CREATE INDEX IF NOT EXISTS payment_orders_user_created_idx
  ON payment_orders (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS payment_orders_status_created_idx
  ON payment_orders (status, created_at DESC);

CREATE INDEX IF NOT EXISTS payment_orders_package_created_idx
  ON payment_orders (credit_package_id, created_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS payment_orders_provider_trade_no_uniq
  ON payment_orders (provider, provider_trade_no)
  WHERE provider_trade_no IS NOT NULL AND provider_trade_no <> '';

CREATE TABLE IF NOT EXISTS alipay_notifies (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  payment_order_id uuid REFERENCES payment_orders(id) ON DELETE SET NULL,
  out_trade_no text NOT NULL,
  trade_no text,
  notify_id text,
  notify_type text,
  notify_time timestamptz,
  trade_status text,
  total_amount_fen int,
  receipt_amount_fen int,
  buyer_pay_amount_fen int,
  seller_id text,
  buyer_id text,
  app_id text,
  sign_type text,
  sign text,
  is_signature_valid boolean NOT NULL DEFAULT false,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  received_at timestamptz NOT NULL DEFAULT now(),
  processed_at timestamptz,
  processing_error text
);

CREATE INDEX IF NOT EXISTS alipay_notifies_out_trade_no_received_idx
  ON alipay_notifies (out_trade_no, received_at DESC);

CREATE INDEX IF NOT EXISTS alipay_notifies_payment_order_received_idx
  ON alipay_notifies (payment_order_id, received_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS alipay_notifies_notify_id_uniq
  ON alipay_notifies (notify_id)
  WHERE notify_id IS NOT NULL AND notify_id <> '';

CREATE TABLE IF NOT EXISTS payment_refunds (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  payment_order_id uuid NOT NULL REFERENCES payment_orders(id) ON DELETE CASCADE,
  out_request_no text NOT NULL,
  refund_amount_fen int NOT NULL CHECK (refund_amount_fen > 0),
  status payment_refund_status NOT NULL DEFAULT 'requested'::payment_refund_status,
  provider_refund_response jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  succeeded_at timestamptz,
  UNIQUE (out_request_no)
);

CREATE INDEX IF NOT EXISTS payment_refunds_order_created_idx
  ON payment_refunds (payment_order_id, created_at DESC);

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
  max_concurrency int NOT NULL DEFAULT 1,
  is_active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider, code)
);

ALTER TABLE models
  ADD COLUMN IF NOT EXISTS token text;

ALTER TABLE models
  ADD COLUMN IF NOT EXISTS max_concurrency int NOT NULL DEFAULT 1;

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
  charged_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  charged_credits int,
  status job_status NOT NULL DEFAULT 'queued',
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  finished_at timestamptz,
  error_message text
);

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

CREATE INDEX IF NOT EXISTS project_parse_jobs_project_created_idx
  ON project_parse_jobs (project_id, created_at DESC);

CREATE INDEX IF NOT EXISTS project_parse_jobs_status_created_idx
  ON project_parse_jobs (status, created_at ASC)
  WHERE status = 'queued'::job_status;

CREATE TABLE IF NOT EXISTS settings (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  type setting_type NOT NULL,
  name text NOT NULL,
  description text,
  origin setting_origin NOT NULL DEFAULT 'manual',
  generation_prompt text,
  generation_prompt_polished text,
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

CREATE INDEX IF NOT EXISTS setting_generation_jobs_status_created_idx
  ON setting_generation_jobs (status, created_at ASC)
  WHERE status = 'queued'::job_status;

CREATE TABLE IF NOT EXISTS setting_images (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  setting_id uuid NOT NULL REFERENCES settings(id) ON DELETE CASCADE,
  asset_id uuid REFERENCES assets(id) ON DELETE RESTRICT,
  source image_source NOT NULL,
  job_id uuid REFERENCES setting_generation_jobs(id) ON DELETE SET NULL,
  is_selected boolean NOT NULL DEFAULT false,
  status shot_image_status NOT NULL DEFAULT 'succeeded',
  error_message text,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS setting_images_setting_created_idx
  ON setting_images (setting_id, created_at DESC);

CREATE INDEX IF NOT EXISTS setting_images_selected_idx
  ON setting_images (setting_id)
  WHERE is_selected = true;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'setting_images_status_asset_chk'
  ) THEN
    ALTER TABLE setting_images
      ADD CONSTRAINT setting_images_status_asset_chk
      CHECK (
        (status = 'succeeded'::shot_image_status AND asset_id IS NOT NULL AND error_message IS NULL)
        OR (status = 'failed'::shot_image_status AND asset_id IS NULL AND error_message IS NOT NULL AND is_selected = false)
      );
  END IF;
END $$;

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
  cover text,
  status shot_status NOT NULL DEFAULT 'not_started',
  duration numeric(4,2), -- Video duration in seconds, e.g. 5.50
  prompt_video text, -- AI prompt for video generation
  prompt_video_polished text, -- Polished AI prompt for video generation
  prompt_first_frame text, -- AI prompt for first frame generation
  prompt_first_frame_polished text, -- Polished AI prompt for first frame generation
  prompt_last_frame text, -- AI prompt for last frame generation
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (episode_id, sort_index)
);

CREATE INDEX IF NOT EXISTS shots_episode_sort_idx
  ON shots (episode_id, sort_index);

CREATE INDEX IF NOT EXISTS shots_episode_status_idx
  ON shots (episode_id, status);

-- Shot can have multiple scenes.
CREATE TABLE IF NOT EXISTS shot_scenes (
  shot_id uuid NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
  setting_id uuid NOT NULL REFERENCES settings(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (shot_id, setting_id)
);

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

CREATE INDEX IF NOT EXISTS shot_scenes_setting_idx
  ON shot_scenes (setting_id);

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

CREATE INDEX IF NOT EXISTS shot_image_jobs_status_created_idx
  ON shot_image_jobs (status, created_at ASC)
  WHERE status = 'queued'::job_status;

CREATE TABLE IF NOT EXISTS shot_images (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  shot_id uuid NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
  asset_id uuid REFERENCES assets(id) ON DELETE RESTRICT,
  source image_source NOT NULL,
  job_id uuid REFERENCES shot_image_jobs(id) ON DELETE SET NULL,
  status shot_image_status NOT NULL DEFAULT 'succeeded',
  error_message text,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS shot_images_shot_created_idx
  ON shot_images (shot_id, created_at DESC);

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'shot_images_status_asset_chk'
  ) THEN
    ALTER TABLE shot_images
      ADD CONSTRAINT shot_images_status_asset_chk
      CHECK (
        (status = 'succeeded'::shot_image_status AND asset_id IS NOT NULL AND error_message IS NULL)
        OR (status = 'failed'::shot_image_status AND asset_id IS NULL AND error_message IS NOT NULL)
      );
  END IF;
END $$;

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

CREATE INDEX IF NOT EXISTS shot_video_jobs_status_created_idx
  ON shot_video_jobs (status, created_at ASC)
  WHERE status = 'queued'::job_status;

-- Credits refund trigger on job failure.
--
-- When a job transitions to (failed|canceled), refund the credits previously charged
-- at enqueue time (if any).
--
-- This relies on the spend ledger idempotency_key format:
--   spend:<spend_type_code>:<job_id>
-- and creates a refund ledger record:
--   refund:<spend_type_code>:<job_id>
--
-- The refund is recorded as kind='adjust' (spend_type_code must be NULL).
CREATE OR REPLACE FUNCTION refund_credits_on_job_failed() RETURNS trigger AS $$
DECLARE
  v_spend_type_code text;
  v_feature_name text;
  v_spend_key text;
  v_refund_key text;
  v_user_id uuid;
  v_amount int;
  v_memo text;
BEGIN
  -- Only refund on status transition to failed/canceled.
  IF (OLD.status IS NOT DISTINCT FROM NEW.status) THEN
    RETURN NEW;
  END IF;
  IF (NEW.status NOT IN ('failed'::job_status, 'canceled'::job_status)) THEN
    RETURN NEW;
  END IF;
  IF (OLD.status IN ('failed'::job_status, 'canceled'::job_status)) THEN
    RETURN NEW;
  END IF;

  v_spend_type_code := TG_ARGV[0];
  v_feature_name := TG_ARGV[1];
  v_spend_key := format('spend:%s:%s', v_spend_type_code, NEW.id);
  v_refund_key := format('refund:%s:%s', v_spend_type_code, NEW.id);

  -- Look up the original spend record.
  SELECT cl.user_id, -cl.delta_credits
  INTO v_user_id, v_amount
  FROM credit_ledger cl
  WHERE cl.kind = 'spend'
    AND cl.idempotency_key = v_spend_key
  LIMIT 1;

  IF v_user_id IS NULL OR v_amount IS NULL OR v_amount <= 0 THEN
    RETURN NEW;
  END IF;

  v_memo := format('%s失败退款：返还%s积分', v_feature_name, v_amount);

  WITH ins AS (
    INSERT INTO credit_ledger (user_id, kind, delta_credits, idempotency_key, memo, metadata)
    VALUES (
      v_user_id,
      'adjust',
      v_amount,
      v_refund_key,
      v_memo,
      jsonb_build_object(
        'job_table', TG_TABLE_NAME,
        'job_id', NEW.id::text,
        'spend_type_code', v_spend_type_code,
        'spend_idempotency_key', v_spend_key,
        'job_status', NEW.status::text
      )
    )
    ON CONFLICT (idempotency_key) DO NOTHING
    RETURNING 1
  )
  UPDATE users
  SET credits_balance = credits_balance + v_amount
  WHERE id = v_user_id AND EXISTS (SELECT 1 FROM ins);

  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_trigger
    WHERE tgname = 'setting_generation_jobs_refund_on_failed'
  ) THEN
    CREATE TRIGGER setting_generation_jobs_refund_on_failed
    AFTER UPDATE OF status ON setting_generation_jobs
    FOR EACH ROW
    EXECUTE FUNCTION refund_credits_on_job_failed('setting_generation_job', '设定图片生成');
  END IF;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_trigger
    WHERE tgname = 'shot_image_jobs_refund_on_failed'
  ) THEN
    CREATE TRIGGER shot_image_jobs_refund_on_failed
    AFTER UPDATE OF status ON shot_image_jobs
    FOR EACH ROW
    EXECUTE FUNCTION refund_credits_on_job_failed('shot_image_job', '分镜图片生成');
  END IF;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_trigger
    WHERE tgname = 'shot_video_jobs_refund_on_failed'
  ) THEN
    CREATE TRIGGER shot_video_jobs_refund_on_failed
    AFTER UPDATE OF status ON shot_video_jobs
    FOR EACH ROW
    EXECUTE FUNCTION refund_credits_on_job_failed('shot_video_job', '分镜视频生成');
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS shot_videos (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  shot_id uuid NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
  asset_id uuid REFERENCES assets(id) ON DELETE RESTRICT,
  job_id uuid REFERENCES shot_video_jobs(id) ON DELETE SET NULL,
  status shot_video_status NOT NULL DEFAULT 'succeeded',
  error_message text,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS shot_videos_shot_created_idx
  ON shot_videos (shot_id, created_at DESC);

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'shot_videos_status_asset_chk'
  ) THEN
    ALTER TABLE shot_videos
      ADD CONSTRAINT shot_videos_status_asset_chk
      CHECK (
        (status = 'succeeded'::shot_video_status AND asset_id IS NOT NULL AND error_message IS NULL)
        OR (status = 'failed'::shot_video_status AND asset_id IS NULL AND error_message IS NOT NULL)
      );
  END IF;
END $$;

ALTER TABLE shots
  ADD COLUMN IF NOT EXISTS adopted_video_id uuid;

ALTER TABLE shots
  ADD COLUMN IF NOT EXISTS cover text;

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
  ADD COLUMN IF NOT EXISTS generation_prompt_polished text,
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
COMMENT ON TYPE payment_provider IS '支付渠道枚举（目前仅 alipay；可扩展 wxpay 等）。';
COMMENT ON TYPE payment_order_status IS '支付订单状态枚举（created创建、paying支付中、succeeded成功、closed已关单、failed失败、refunded已退款）。';
COMMENT ON TYPE payment_refund_status IS '退款状态枚举（requested申请中、succeeded成功、failed失败、canceled取消）。';

COMMENT ON TABLE project_members IS '项目团队成员/协作权限表（一个项目可有多个成员）。';
COMMENT ON COLUMN project_members.project_id IS '项目 ID。';
COMMENT ON COLUMN project_members.user_id IS '成员用户 ID。';
COMMENT ON COLUMN project_members.role IS '成员角色/权限等级。';
COMMENT ON COLUMN project_members.added_by_user_id IS '添加该成员的操作者用户 ID（可为空）。';
COMMENT ON COLUMN project_members.name IS '成员名称（用于项目团队内展示；可与用户昵称不同）。';
COMMENT ON COLUMN project_members.remark IS '成员备注（可选，如职位/说明）。';
COMMENT ON TYPE shot_status IS '分镜制作状态：not_started未开始、in_progress制作中、done已完成。';
COMMENT ON TYPE video_mode IS '视频生成模式：image_to_video单图生成视频、first_last_frame首尾帧生成视频、other预留模式。';
COMMENT ON TYPE model_type IS '模型类型：images图片模型、videos视频模型。';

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
COMMENT ON COLUMN models.type IS '模型类型（images/videos）。';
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
COMMENT ON COLUMN settings.generation_prompt_polished IS '提示词润色后的结果（可选）。';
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
COMMENT ON COLUMN setting_generation_jobs.params IS '生成参数（JSON，如 {"size":"2k","image":[],"watermark":false}）。';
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
COMMENT ON COLUMN setting_images.status IS '记录状态（成功/失败）。';
COMMENT ON COLUMN setting_images.error_message IS '失败原因（status=failed 时必填）。';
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
COMMENT ON COLUMN shots.cover IS '封面图片地址（可选；图片 URL）。';
COMMENT ON COLUMN shots.status IS '制作状态（未开始/制作中/已完成）。';
COMMENT ON COLUMN shots.created_at IS '创建时间。';
COMMENT ON COLUMN shots.updated_at IS '更新时间（应用侧维护）。';
COMMENT ON COLUMN shots.adopted_video_id IS '已采用的视频ID（shot_videos）。';
COMMENT ON COLUMN shots.search_tsv IS '全文检索向量（由 description 生成，GIN 索引）。';

COMMENT ON TABLE shot_scenes IS '镜头-场景关联表（一个镜头可包含多个场景/地点）。';
COMMENT ON COLUMN shot_scenes.shot_id IS '镜头ID。';
COMMENT ON COLUMN shot_scenes.setting_id IS '场景设定ID（settings.type=scene，应用侧保证）。';
COMMENT ON COLUMN shot_scenes.created_at IS '创建时间。';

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
COMMENT ON COLUMN shot_image_jobs.params IS '生成参数（JSON，如 {"size":"2k","image":[],"watermark":false}）。';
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
COMMENT ON COLUMN shot_images.status IS '记录状态（成功/失败）。';
COMMENT ON COLUMN shot_images.error_message IS '失败原因（status=failed 时必填）。';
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
COMMENT ON COLUMN shot_video_jobs.params IS '生成参数（JSON，如 {"ratio":"16:9","prompt":"...","watermark":false}）。';
COMMENT ON COLUMN shot_video_jobs.created_at IS '创建时间。';
COMMENT ON COLUMN shot_video_jobs.started_at IS '开始时间。';
COMMENT ON COLUMN shot_video_jobs.finished_at IS '结束时间。';
COMMENT ON COLUMN shot_video_jobs.error_message IS '失败原因（可选）。';

COMMENT ON TABLE shot_videos IS '镜头视频产物列表（生成得到的视频，指向 assets）。';
COMMENT ON COLUMN shot_videos.id IS '记录ID（UUID）。';
COMMENT ON COLUMN shot_videos.shot_id IS '所属镜头。';
COMMENT ON COLUMN shot_videos.asset_id IS '视频素材（assets）。';
COMMENT ON COLUMN shot_videos.job_id IS '对应视频生成任务（可选）。';
COMMENT ON COLUMN shot_videos.status IS '记录状态（成功/失败）。';
COMMENT ON COLUMN shot_videos.error_message IS '失败原因（status=failed 时必填）。';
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

COMMENT ON TABLE payment_orders IS '支付订单（用于积分套餐充值；对接三方支付的业务订单源）。';
COMMENT ON COLUMN payment_orders.id IS '支付订单ID（UUID）。';
COMMENT ON COLUMN payment_orders.user_id IS '下单用户ID。';
COMMENT ON COLUMN payment_orders.provider IS '支付渠道（当前 alipay）。';
COMMENT ON COLUMN payment_orders.status IS '订单状态。';
COMMENT ON COLUMN payment_orders.credit_package_id IS '购买的积分套餐ID（credit_packages）。';
COMMENT ON COLUMN payment_orders.out_trade_no IS '商户订单号（全局唯一；用于支付宝 out_trade_no）。';
COMMENT ON COLUMN payment_orders.amount_fen IS '订单金额（分；整数，避免浮点误差）。';
COMMENT ON COLUMN payment_orders.currency IS '币种（默认 CNY）。';
COMMENT ON COLUMN payment_orders.subject IS '订单标题（用于支付宝展示）。';
COMMENT ON COLUMN payment_orders.body IS '订单描述（可选）。';
COMMENT ON COLUMN payment_orders.client_ip IS '客户端IP（可选）。';
COMMENT ON COLUMN payment_orders.user_agent IS '客户端UA（可选）。';
COMMENT ON COLUMN payment_orders.return_url IS '同步跳转地址（H5 支付可选；最终结果以异步通知为准）。';
COMMENT ON COLUMN payment_orders.notify_url IS '异步通知地址（可选；通常使用服务端统一配置）。';
COMMENT ON COLUMN payment_orders.provider_trade_no IS '三方交易号（支付宝 trade_no；支付成功后才有）。';
COMMENT ON COLUMN payment_orders.provider_buyer_id IS '三方买家标识（如支付宝 buyer_id，可选）。';
COMMENT ON COLUMN payment_orders.provider_seller_id IS '三方卖家标识（如支付宝 seller_id，可选）。';
COMMENT ON COLUMN payment_orders.provider_app_id IS '三方应用ID（如支付宝 app_id，可选）。';
COMMENT ON COLUMN payment_orders.provider_request IS '创建支付请求参数（JSON，便于审计/排错）。';
COMMENT ON COLUMN payment_orders.provider_response IS '创建支付响应/回执（JSON，便于审计/排错）。';
COMMENT ON COLUMN payment_orders.created_at IS '创建时间。';
COMMENT ON COLUMN payment_orders.updated_at IS '更新时间。';
COMMENT ON COLUMN payment_orders.expires_at IS '过期时间（超时未支付可据此关单）。';
COMMENT ON COLUMN payment_orders.paid_at IS '支付成功时间（本系统记录）。';
COMMENT ON COLUMN payment_orders.closed_at IS '关单时间（本系统记录）。';

COMMENT ON TABLE alipay_notifies IS '支付宝异步通知记录（notify_url 回调原样落库，用于审计、幂等与补单排查）。';
COMMENT ON COLUMN alipay_notifies.id IS '通知记录ID（UUID）。';
COMMENT ON COLUMN alipay_notifies.payment_order_id IS '关联的支付订单ID（可为空：异常/未知 out_trade_no 也可落库）。';
COMMENT ON COLUMN alipay_notifies.out_trade_no IS '商户订单号（支付宝参数 out_trade_no）。';
COMMENT ON COLUMN alipay_notifies.trade_no IS '支付宝交易号（trade_no）。';
COMMENT ON COLUMN alipay_notifies.notify_id IS '支付宝通知ID（用于幂等；可能为空）。';
COMMENT ON COLUMN alipay_notifies.notify_type IS '通知类型（可选）。';
COMMENT ON COLUMN alipay_notifies.notify_time IS '通知时间（支付宝参数，可能带时区；解析失败可为空）。';
COMMENT ON COLUMN alipay_notifies.trade_status IS '交易状态（如 TRADE_SUCCESS/TRADE_FINISHED）。';
COMMENT ON COLUMN alipay_notifies.total_amount_fen IS '订单金额（分；从 total_amount 换算，可选）。';
COMMENT ON COLUMN alipay_notifies.receipt_amount_fen IS '实收金额（分；可选）。';
COMMENT ON COLUMN alipay_notifies.buyer_pay_amount_fen IS '买家付款金额（分；可选）。';
COMMENT ON COLUMN alipay_notifies.seller_id IS '卖家支付宝用户号（可选）。';
COMMENT ON COLUMN alipay_notifies.buyer_id IS '买家支付宝用户号（可选）。';
COMMENT ON COLUMN alipay_notifies.app_id IS '支付宝应用ID（可选）。';
COMMENT ON COLUMN alipay_notifies.sign_type IS '签名类型（如 RSA2）。';
COMMENT ON COLUMN alipay_notifies.sign IS '签名值。';
COMMENT ON COLUMN alipay_notifies.is_signature_valid IS '验签是否通过。';
COMMENT ON COLUMN alipay_notifies.payload IS '完整通知参数（JSON）。';
COMMENT ON COLUMN alipay_notifies.received_at IS '本系统接收时间。';
COMMENT ON COLUMN alipay_notifies.processed_at IS '本系统处理完成时间（可选）。';
COMMENT ON COLUMN alipay_notifies.processing_error IS '处理错误信息（可选）。';

COMMENT ON TABLE payment_refunds IS '退款记录（关联支付订单；用于退款幂等、审计与对账）。';
COMMENT ON COLUMN payment_refunds.id IS '退款记录ID（UUID）。';
COMMENT ON COLUMN payment_refunds.payment_order_id IS '关联的支付订单ID。';
COMMENT ON COLUMN payment_refunds.out_request_no IS '退款请求号（商户侧幂等键；支付宝 out_request_no）。';
COMMENT ON COLUMN payment_refunds.refund_amount_fen IS '退款金额（分）。';
COMMENT ON COLUMN payment_refunds.status IS '退款状态。';
COMMENT ON COLUMN payment_refunds.provider_refund_response IS '三方退款响应（JSON）。';
COMMENT ON COLUMN payment_refunds.created_at IS '创建时间。';
COMMENT ON COLUMN payment_refunds.updated_at IS '更新时间。';
COMMENT ON COLUMN payment_refunds.succeeded_at IS '退款成功时间（本系统记录，可选）。';

ALTER TABLE shots
  ADD COLUMN IF NOT EXISTS duration numeric(4,2), -- duration in seconds, e.g. 5.50
  ADD COLUMN IF NOT EXISTS prompt_video text,
  ADD COLUMN IF NOT EXISTS prompt_video_polished text,
  ADD COLUMN IF NOT EXISTS prompt_first_frame text,
  ADD COLUMN IF NOT EXISTS prompt_first_frame_polished text,
  ADD COLUMN IF NOT EXISTS prompt_last_frame text;

COMMENT ON COLUMN shots.duration IS 'Video duration in seconds';
COMMENT ON COLUMN shots.prompt_video IS 'AI prompt for video generation';
COMMENT ON COLUMN shots.prompt_video_polished IS 'AI prompt for video generation (polished)';
COMMENT ON COLUMN shots.prompt_first_frame IS 'AI prompt for first frame generation';
COMMENT ON COLUMN shots.prompt_first_frame_polished IS 'AI prompt for first frame generation (polished)';
COMMENT ON COLUMN shots.prompt_last_frame IS 'AI prompt for last frame generation';

ALTER TABLE project_parse_jobs
  ADD COLUMN IF NOT EXISTS script_url text,
  ADD COLUMN IF NOT EXISTS episode_id uuid,
  ADD COLUMN IF NOT EXISTS style_code text,
  ADD COLUMN IF NOT EXISTS updated_at timestamptz DEFAULT now(),
  ADD COLUMN IF NOT EXISTS charged_user_id uuid,
  ADD COLUMN IF NOT EXISTS charged_credits int;

COMMENT ON COLUMN project_parse_jobs.script_url IS 'Script file URL';
COMMENT ON COLUMN project_parse_jobs.episode_id IS 'Target Episode ID';
COMMENT ON COLUMN project_parse_jobs.style_code IS 'Style code (e.g. anime)';
COMMENT ON COLUMN project_parse_jobs.charged_user_id IS 'Which user paid credits for this job (optional).';
COMMENT ON COLUMN project_parse_jobs.charged_credits IS 'How many credits were charged for this job (optional).';

-- Auto-refund parse job credits on status transition to failed/canceled.
CREATE OR REPLACE FUNCTION refund_project_parse_job_credits()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  v_idempotency_key text;
  v_memo text;
BEGIN
  IF TG_OP <> 'UPDATE' THEN
    RETURN NEW;
  END IF;

  IF NEW.status IS NULL OR OLD.status IS NULL THEN
    RETURN NEW;
  END IF;

  IF NEW.status = OLD.status THEN
    RETURN NEW;
  END IF;

  IF NEW.status NOT IN ('failed', 'canceled') THEN
    RETURN NEW;
  END IF;

  IF NEW.charged_user_id IS NULL OR NEW.charged_credits IS NULL OR NEW.charged_credits <= 0 THEN
    RETURN NEW;
  END IF;

  v_idempotency_key := 'refund:parse_job:' || NEW.id::text;
  v_memo := 'Refund parse job: ' || NEW.charged_credits::text || ' credits';

  WITH ins AS (
    INSERT INTO credit_ledger (user_id, kind, delta_credits, idempotency_key, memo, metadata)
    VALUES (
      NEW.charged_user_id,
      'adjust',
      NEW.charged_credits,
      v_idempotency_key,
      v_memo,
      jsonb_build_object(
        'parse_job_id', NEW.id::text,
        'reason', NEW.status::text
      )
    )
    ON CONFLICT (idempotency_key) DO NOTHING
    RETURNING 1
  )
  UPDATE users
  SET credits_balance = credits_balance + NEW.charged_credits
  WHERE id = NEW.charged_user_id
    AND EXISTS (SELECT 1 FROM ins);

  RETURN NEW;
END;
$$;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_trigger
    WHERE tgname = 'trg_project_parse_jobs_refund'
  ) THEN
    CREATE TRIGGER trg_project_parse_jobs_refund
    AFTER UPDATE OF status ON project_parse_jobs
    FOR EACH ROW
    EXECUTE FUNCTION refund_project_parse_job_credits();
  END IF;
END $$;
