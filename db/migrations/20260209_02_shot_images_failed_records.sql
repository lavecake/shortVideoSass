-- Allow failed image generation attempts to be stored in shot_images for UI history.

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'shot_image_status') THEN
    CREATE TYPE shot_image_status AS ENUM ('succeeded', 'failed');
  END IF;
END $$;

ALTER TABLE shot_images
  ALTER COLUMN asset_id DROP NOT NULL;

ALTER TABLE shot_images
  ADD COLUMN IF NOT EXISTS status shot_image_status NOT NULL DEFAULT 'succeeded',
  ADD COLUMN IF NOT EXISTS error_message text;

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

COMMENT ON COLUMN shot_images.status IS '记录状态（成功/失败）。';
COMMENT ON COLUMN shot_images.error_message IS '失败原因（status=failed 时必填）。';
