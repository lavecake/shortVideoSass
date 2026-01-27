-- Refund records (for future refund support; keeps data model complete for reconciliation).

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'payment_refund_status') THEN
    CREATE TYPE payment_refund_status AS ENUM ('requested', 'succeeded', 'failed', 'canceled');
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS payment_refunds (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  payment_order_id uuid NOT NULL REFERENCES payment_orders(id) ON DELETE CASCADE,
  out_request_no text NOT NULL,
  refund_amount_fen int NOT NULL CHECK (refund_amount_fen > 0),
  status payment_refund_status NOT NULL DEFAULT 'requested'::payment_refund_status,
  provider_refund_response jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  succeeded_at timestamptz,
  UNIQUE (out_request_no)
);

CREATE INDEX IF NOT EXISTS payment_refunds_order_created_idx
  ON payment_refunds (payment_order_id, created_at DESC);

COMMENT ON TYPE payment_refund_status IS '退款状态枚举（requested申请中、succeeded成功、failed失败、canceled取消）。';

COMMENT ON TABLE payment_refunds IS '退款记录（关联支付订单；用于退款幂等、审计与对账）。';
COMMENT ON COLUMN payment_refunds.id IS '退款记录ID（UUID）。';
COMMENT ON COLUMN payment_refunds.payment_order_id IS '关联的支付订单ID。';
COMMENT ON COLUMN payment_refunds.out_request_no IS '退款请求号（商户侧幂等键；支付宝 out_request_no）。';
COMMENT ON COLUMN payment_refunds.refund_amount_fen IS '退款金额（分）。';
COMMENT ON COLUMN payment_refunds.status IS '退款状态。';
COMMENT ON COLUMN payment_refunds.provider_refund_response IS '三方退款响应（JSON）。';
COMMENT ON COLUMN payment_refunds.created_at IS '创建时间。';
COMMENT ON COLUMN payment_refunds.updated_at IS '更新时间。';
COMMENT ON COLUMN payment_refunds.succeeded_at IS '退款成功时间（本系统记录，可选）。';

