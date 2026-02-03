-- Add `cover` to shots: stores an optional cover image URL.

ALTER TABLE shots
  ADD COLUMN IF NOT EXISTS cover text;

COMMENT ON COLUMN shots.cover IS '封面图片地址（可选；图片 URL）。';

