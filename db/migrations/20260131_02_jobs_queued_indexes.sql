-- Migration: queued-job polling indexes for gateway workers
-- Note: do NOT wrap this file in BEGIN/COMMIT; the migration runner handles transactions.

-- setting_generation_jobs: speed up status=queued polling
CREATE INDEX IF NOT EXISTS setting_generation_jobs_status_created_idx
  ON setting_generation_jobs (status, created_at ASC)
  WHERE status = 'queued'::job_status;

-- shot_image_jobs: speed up status=queued polling
CREATE INDEX IF NOT EXISTS shot_image_jobs_status_created_idx
  ON shot_image_jobs (status, created_at ASC)
  WHERE status = 'queued'::job_status;

-- shot_video_jobs: speed up status=queued polling
CREATE INDEX IF NOT EXISTS shot_video_jobs_status_created_idx
  ON shot_video_jobs (status, created_at ASC)
  WHERE status = 'queued'::job_status;

