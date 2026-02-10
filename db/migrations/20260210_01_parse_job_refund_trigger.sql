-- Auto-refund parse job credits when job is finalized as failed/canceled.
--
-- This makes refunds reliable even if job status is updated by external workers
-- (e.g. a Python service) that bypass the Go API.

CREATE OR REPLACE FUNCTION refund_project_parse_job_credits()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  v_idempotency_key text;
  v_memo text;
BEGIN
  -- Only on status transition into a terminal failure state.
  IF TG_OP <> 'UPDATE' THEN
    RETURN NEW;
  END IF;

  IF NEW.status IS NULL OR OLD.status IS NULL THEN
    RETURN NEW;
  END IF;

  IF NEW.status = OLD.status THEN
    RETURN NEW;
  END IF;

  IF NEW.status NOT IN ('failed', 'canceled') THEN
    RETURN NEW;
  END IF;

  IF NEW.charged_user_id IS NULL OR NEW.charged_credits IS NULL OR NEW.charged_credits <= 0 THEN
    RETURN NEW;
  END IF;

  v_idempotency_key := 'refund:parse_job:' || NEW.id::text;
  v_memo := 'Refund parse job: ' || NEW.charged_credits::text || ' credits';

  -- Idempotent refund: insert ledger first; only update balance if insertion succeeded.
  WITH ins AS (
    INSERT INTO credit_ledger (user_id, kind, delta_credits, idempotency_key, memo, metadata)
    VALUES (
      NEW.charged_user_id,
      'adjust',
      NEW.charged_credits,
      v_idempotency_key,
      v_memo,
      jsonb_build_object(
        'parse_job_id', NEW.id::text,
        'reason', NEW.status::text
      )
    )
    ON CONFLICT (idempotency_key) DO NOTHING
    RETURNING 1
  )
  UPDATE users
  SET credits_balance = credits_balance + NEW.charged_credits
  WHERE id = NEW.charged_user_id
    AND EXISTS (SELECT 1 FROM ins);

  RETURN NEW;
END;
$$;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_trigger
    WHERE tgname = 'trg_project_parse_jobs_refund'
  ) THEN
    CREATE TRIGGER trg_project_parse_jobs_refund
    AFTER UPDATE OF status ON project_parse_jobs
    FOR EACH ROW
    EXECUTE FUNCTION refund_project_parse_job_credits();
  END IF;
END $$;

