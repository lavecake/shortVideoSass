-- Drop shots.scene_setting_id (no longer needed).
-- Scenes are managed via shot_scenes only.

ALTER TABLE shots
  DROP CONSTRAINT IF EXISTS shots_scene_setting_fk;

ALTER TABLE shots
  DROP COLUMN IF EXISTS scene_setting_id;
