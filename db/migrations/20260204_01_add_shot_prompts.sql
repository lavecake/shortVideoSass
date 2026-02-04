-- Add AI prompt fields and duration to shots table

ALTER TABLE shots
  ADD COLUMN IF NOT EXISTS duration numeric(4,2), -- duration in seconds, e.g. 5.50
  ADD COLUMN IF NOT EXISTS prompt_video text,
  ADD COLUMN IF NOT EXISTS prompt_first_frame text,
  ADD COLUMN IF NOT EXISTS prompt_last_frame text;

COMMENT ON COLUMN shots.duration IS 'Video duration in seconds';
COMMENT ON COLUMN shots.prompt_video IS 'AI prompt for video generation';
COMMENT ON COLUMN shots.prompt_first_frame IS 'AI prompt for first frame generation';
COMMENT ON COLUMN shots.prompt_last_frame IS 'AI prompt for last frame generation';
