-- Speeds up worker dequeue for parse jobs.
-- The worker typically scans: WHERE status='queued' ORDER BY created_at ASC LIMIT N
CREATE INDEX IF NOT EXISTS project_parse_jobs_status_created_idx
  ON project_parse_jobs (status, created_at ASC)
  WHERE status = 'queued'::job_status;

