-- Add shot_scenes to support multiple scenes per shot.

CREATE TABLE IF NOT EXISTS shot_scenes (
  shot_id uuid NOT NULL REFERENCES shots(id) ON DELETE CASCADE,
  setting_id uuid NOT NULL REFERENCES settings(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (shot_id, setting_id)
);

CREATE INDEX IF NOT EXISTS shot_scenes_setting_idx
  ON shot_scenes (setting_id);
COMMENT ON TABLE shot_scenes IS '镜头-场景关联表（一个镜头可包含多个场景/地点）。';
COMMENT ON COLUMN shot_scenes.shot_id IS '镜头ID。';
COMMENT ON COLUMN shot_scenes.setting_id IS '场景设定ID（settings.type=scene，应用侧保证）。';
COMMENT ON COLUMN shot_scenes.created_at IS '创建时间。';
