-- Migration: model_type enum values image/video -> images/videos
-- Note: do NOT wrap this file in BEGIN/COMMIT; the migration runner handles transactions.

DO $$
BEGIN
  -- Safety: only attempt to alter if the enum type exists.
  IF EXISTS (SELECT 1 FROM pg_type WHERE typname = 'model_type') THEN
    -- Rename 'image' -> 'images' if needed.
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

    -- Rename 'video' -> 'videos' if needed.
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

COMMENT ON TYPE model_type IS '模型类型：images图片模型、videos视频模型。';

