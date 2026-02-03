-- Backfill shot status based on adopted_video_id.
-- Rule: if shots.adopted_video_id is set, then shots.status should be 'done'.

UPDATE shots
SET status = 'done'::shot_status,
    updated_at = now()
WHERE adopted_video_id IS NOT NULL
  AND status IS DISTINCT FROM 'done'::shot_status;

