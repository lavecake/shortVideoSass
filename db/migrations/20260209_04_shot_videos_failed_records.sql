-- Allow failed video generation attempts to be stored in shot_videos for UI history.

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'shot_video_status') THEN
    CREATE TYPE shot_video_status AS ENUM ('succeeded', 'failed');
  END IF;
END $$;

ALTER TABLE shot_videos
  ALTER COLUMN asset_id DROP NOT NULL;

ALTER TABLE shot_videos
  ADD COLUMN IF NOT EXISTS status shot_video_status NOT NULL DEFAULT 'succeeded',
  ADD COLUMN IF NOT EXISTS error_message text;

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

COMMENT ON COLUMN shot_videos.status IS '记录状态（成功/失败）。';
COMMENT ON COLUMN shot_videos.error_message IS '失败原因（status=failed 时必填）。';
