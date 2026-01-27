-- Store Alipay async notifications (notify_url) for auditing and idempotent processing.

CREATE TABLE IF NOT EXISTS alipay_notifies (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  payment_order_id uuid REFERENCES payment_orders(id) ON DELETE SET NULL,
  out_trade_no text NOT NULL,
  trade_no text,
  notify_id text,
  notify_type text,
  notify_time timestamptz,
  trade_status text,
  total_amount_fen int,
  receipt_amount_fen int,
  buyer_pay_amount_fen int,
  seller_id text,
  buyer_id text,
  app_id text,
  sign_type text,
  sign text,
  is_signature_valid boolean NOT NULL DEFAULT false,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  received_at timestamptz NOT NULL DEFAULT now(),
  processed_at timestamptz,
  processing_error text
);

CREATE INDEX IF NOT EXISTS alipay_notifies_out_trade_no_received_idx
  ON alipay_notifies (out_trade_no, received_at DESC);

CREATE INDEX IF NOT EXISTS alipay_notifies_payment_order_received_idx
  ON alipay_notifies (payment_order_id, received_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS alipay_notifies_notify_id_uniq
  ON alipay_notifies (notify_id)
  WHERE notify_id IS NOT NULL AND notify_id <> '';

COMMENT ON TABLE alipay_notifies IS '支付宝异步通知记录（notify_url 回调原样落库，用于审计、幂等与补单排查）。';
COMMENT ON COLUMN alipay_notifies.id IS '通知记录ID（UUID）。';
COMMENT ON COLUMN alipay_notifies.payment_order_id IS '关联的支付订单ID（可为空：异常/未知 out_trade_no 也可落库）。';
COMMENT ON COLUMN alipay_notifies.out_trade_no IS '商户订单号（支付宝参数 out_trade_no）。';
COMMENT ON COLUMN alipay_notifies.trade_no IS '支付宝交易号（trade_no）。';
COMMENT ON COLUMN alipay_notifies.notify_id IS '支付宝通知ID（用于幂等；可能为空）。';
COMMENT ON COLUMN alipay_notifies.notify_type IS '通知类型（可选）。';
COMMENT ON COLUMN alipay_notifies.notify_time IS '通知时间（支付宝参数，可能带时区；解析失败可为空）。';
COMMENT ON COLUMN alipay_notifies.trade_status IS '交易状态（如 TRADE_SUCCESS/TRADE_FINISHED）。';
COMMENT ON COLUMN alipay_notifies.total_amount_fen IS '订单金额（分；从 total_amount 换算，可选）。';
COMMENT ON COLUMN alipay_notifies.receipt_amount_fen IS '实收金额（分；可选）。';
COMMENT ON COLUMN alipay_notifies.buyer_pay_amount_fen IS '买家付款金额（分；可选）。';
COMMENT ON COLUMN alipay_notifies.seller_id IS '卖家支付宝用户号（可选）。';
COMMENT ON COLUMN alipay_notifies.buyer_id IS '买家支付宝用户号（可选）。';
COMMENT ON COLUMN alipay_notifies.app_id IS '支付宝应用ID（可选）。';
COMMENT ON COLUMN alipay_notifies.sign_type IS '签名类型（如 RSA2）。';
COMMENT ON COLUMN alipay_notifies.sign IS '签名值。';
COMMENT ON COLUMN alipay_notifies.is_signature_valid IS '验签是否通过。';
COMMENT ON COLUMN alipay_notifies.payload IS '完整通知参数（JSON）。';
COMMENT ON COLUMN alipay_notifies.received_at IS '本系统接收时间。';
COMMENT ON COLUMN alipay_notifies.processed_at IS '本系统处理完成时间（可选）。';
COMMENT ON COLUMN alipay_notifies.processing_error IS '处理错误信息（可选）。';

