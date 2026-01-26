-- Create credits balance snapshot on users, plus credit ledger table (积分流水/账本).
-- Design goals:
-- - Ledger stores authoritative, auditable deltas.
-- - `spend_type_code` is a flexible code mapped by config (no job ID linkage).
-- - `idempotency_key` prevents double booking on retries.

ALTER TABLE users
  ADD COLUMN IF NOT EXISTS credits_balance int NOT NULL DEFAULT 0;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'users_credits_balance_nonneg_chk'
  ) THEN
    ALTER TABLE users
      ADD CONSTRAINT users_credits_balance_nonneg_chk
      CHECK (credits_balance >= 0);
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS credit_ledger (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind text NOT NULL,
  spend_type_code text,
  delta_credits int NOT NULL CHECK (delta_credits <> 0),
  idempotency_key text NOT NULL,
  memo text,
  metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (idempotency_key),
  CONSTRAINT credit_ledger_kind_chk CHECK (kind IN ('earn', 'spend', 'adjust')),
  CONSTRAINT credit_ledger_spend_type_chk CHECK (
    (kind = 'spend' AND spend_type_code IS NOT NULL AND char_length(btrim(spend_type_code)) > 0)
    OR
    (kind <> 'spend' AND spend_type_code IS NULL)
  )
);

CREATE INDEX IF NOT EXISTS credit_ledger_user_created_idx
  ON credit_ledger (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS credit_ledger_user_kind_created_idx
  ON credit_ledger (user_id, kind, created_at DESC);

CREATE INDEX IF NOT EXISTS credit_ledger_user_spend_type_created_idx
  ON credit_ledger (user_id, spend_type_code, created_at DESC)
  WHERE kind = 'spend';

COMMENT ON COLUMN users.credits_balance IS '积分余额快照（用于快速读取；变动明细以 credit_ledger 为准）。';

COMMENT ON TABLE credit_ledger IS '积分变动流水/账本：每一笔积分加减都写入一条记录，用于明细与对账。';
COMMENT ON COLUMN credit_ledger.id IS '流水ID（UUID）。';
COMMENT ON COLUMN credit_ledger.user_id IS '用户ID。';
COMMENT ON COLUMN credit_ledger.kind IS '变动类别：earn入账、spend扣费、adjust人工调整/补偿等。';
COMMENT ON COLUMN credit_ledger.spend_type_code IS '扣费类型代码（仅 kind=spend 时填写；与 config 映射展示/定价）。';
COMMENT ON COLUMN credit_ledger.delta_credits IS '积分变化量（正数入账/调整，负数扣费；不可为 0）。';
COMMENT ON COLUMN credit_ledger.idempotency_key IS '幂等键（防止重复记账；建议全局唯一）。';
COMMENT ON COLUMN credit_ledger.memo IS '备注（可选，如客服原因/活动说明）。';
COMMENT ON COLUMN credit_ledger.metadata IS '扩展元数据（JSON：如定价版本/来源渠道/请求信息等）。';
COMMENT ON COLUMN credit_ledger.created_at IS '创建时间。';
