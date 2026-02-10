-- Auto-refund credits when generation jobs fail/canceled.
--
-- This makes refunds reliable even if job status is updated by external workers
-- (e.g. a Python service) that bypass the Go API.
--
-- Design:
-- - At enqueue time, we spend credits with idempotency_key:
--     spend:<spend_type_code>:<job_id>
-- - On failure/cancel, we refund credits with idempotency_key:
--     refund:<spend_type_code>:<job_id>

CREATE OR REPLACE FUNCTION refund_credits_on_job_failed() RETURNS trigger AS $$
DECLARE
  v_spend_type_code text;
  v_feature_name text;
  v_spend_key text;
  v_refund_key text;
  v_user_id uuid;
  v_amount int;
  v_memo text;
BEGIN
  -- Only refund on status transition to failed/canceled.
  IF (OLD.status IS NOT DISTINCT FROM NEW.status) THEN
    RETURN NEW;
  END IF;
  IF (NEW.status NOT IN ('failed'::job_status, 'canceled'::job_status)) THEN
    RETURN NEW;
  END IF;
  IF (OLD.status IN ('failed'::job_status, 'canceled'::job_status)) THEN
    RETURN NEW;
  END IF;

  v_spend_type_code := TG_ARGV[0];
  v_feature_name := TG_ARGV[1];
  v_spend_key := format('spend:%s:%s', v_spend_type_code, NEW.id);
  v_refund_key := format('refund:%s:%s', v_spend_type_code, NEW.id);

  -- Look up the original spend record.
  SELECT cl.user_id, -cl.delta_credits
  INTO v_user_id, v_amount
  FROM credit_ledger cl
  WHERE cl.kind = 'spend'
    AND cl.idempotency_key = v_spend_key
  LIMIT 1;

  IF v_user_id IS NULL OR v_amount IS NULL OR v_amount <= 0 THEN
    RETURN NEW;
  END IF;

  v_memo := format('%s失败退款：返还%s积分', v_feature_name, v_amount);

  -- Idempotent refund: insert ledger first; only update balance if insertion succeeded.
  WITH ins AS (
    INSERT INTO credit_ledger (user_id, kind, delta_credits, idempotency_key, memo, metadata)
    VALUES (
      v_user_id,
      'adjust',
      v_amount,
      v_refund_key,
      v_memo,
      jsonb_build_object(
        'job_table', TG_TABLE_NAME,
        'job_id', NEW.id::text,
        'spend_type_code', v_spend_type_code,
        'spend_idempotency_key', v_spend_key,
        'job_status', NEW.status::text
      )
    )
    ON CONFLICT (idempotency_key) DO NOTHING
    RETURNING 1
  )
  UPDATE users
  SET credits_balance = credits_balance + v_amount
  WHERE id = v_user_id
    AND EXISTS (SELECT 1 FROM ins);

  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_trigger
    WHERE tgname = 'setting_generation_jobs_refund_on_failed'
  ) THEN
    CREATE TRIGGER setting_generation_jobs_refund_on_failed
    AFTER UPDATE OF status ON setting_generation_jobs
    FOR EACH ROW
    EXECUTE FUNCTION refund_credits_on_job_failed('setting_generation_job', '设定图片生成');
  END IF;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_trigger
    WHERE tgname = 'shot_image_jobs_refund_on_failed'
  ) THEN
    CREATE TRIGGER shot_image_jobs_refund_on_failed
    AFTER UPDATE OF status ON shot_image_jobs
    FOR EACH ROW
    EXECUTE FUNCTION refund_credits_on_job_failed('shot_image_job', '分镜图片生成');
  END IF;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_trigger
    WHERE tgname = 'shot_video_jobs_refund_on_failed'
  ) THEN
    CREATE TRIGGER shot_video_jobs_refund_on_failed
    AFTER UPDATE OF status ON shot_video_jobs
    FOR EACH ROW
    EXECUTE FUNCTION refund_credits_on_job_failed('shot_video_job', '分镜视频生成');
  END IF;
END $$;
