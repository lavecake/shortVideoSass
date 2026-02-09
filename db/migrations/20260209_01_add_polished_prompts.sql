-- Add polished prompt fields for settings and shots.

ALTER TABLE settings
  ADD COLUMN IF NOT EXISTS generation_prompt_polished text;

COMMENT ON COLUMN settings.generation_prompt_polished IS '提示词润色后的结果（可选）。';

ALTER TABLE shots
  ADD COLUMN IF NOT EXISTS prompt_video_polished text,
  ADD COLUMN IF NOT EXISTS prompt_first_frame_polished text;

COMMENT ON COLUMN shots.prompt_video_polished IS 'AI prompt for video generation (polished)';
COMMENT ON COLUMN shots.prompt_first_frame_polished IS 'AI prompt for first frame generation (polished)';
