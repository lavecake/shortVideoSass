-- Create payment orders for credit package top-ups (Alipay WAP first, extensible to other providers).
-- Design goals:
-- - A provider-agnostic order table (`payment_orders`) is the source of truth.
-- - `out_trade_no` is globally unique and used for idempotency & reconciliation.
-- - Amount is stored in fen (integer) to avoid float issues.

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'payment_provider') THEN
    CREATE TYPE payment_provider AS ENUM ('alipay');
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'payment_order_status') THEN
    CREATE TYPE payment_order_status AS ENUM (
      'created',
      'paying',
      'succeeded',
      'closed',
      'failed',
      'refunded'
    );
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS payment_orders (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider payment_provider NOT NULL DEFAULT 'alipay'::payment_provider,
  status payment_order_status NOT NULL DEFAULT 'created'::payment_order_status,
  credit_package_id uuid NOT NULL REFERENCES credit_packages(id) ON DELETE RESTRICT,
  out_trade_no text NOT NULL,
  amount_fen int NOT NULL CHECK (amount_fen > 0),
  currency text NOT NULL DEFAULT 'CNY',
  subject text NOT NULL,
  body text,
  client_ip inet,
  user_agent text,
  return_url text,
  notify_url text,
  provider_trade_no text,
  provider_buyer_id text,
  provider_seller_id text,
  provider_app_id text,
  provider_request jsonb NOT NULL DEFAULT '{}'::jsonb,
  provider_response jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz,
  paid_at timestamptz,
  closed_at timestamptz,
  UNIQUE (out_trade_no)
);

CREATE INDEX IF NOT EXISTS payment_orders_user_created_idx
  ON payment_orders (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS payment_orders_status_created_idx
  ON payment_orders (status, created_at DESC);

CREATE INDEX IF NOT EXISTS payment_orders_package_created_idx
  ON payment_orders (credit_package_id, created_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS payment_orders_provider_trade_no_uniq
  ON payment_orders (provider, provider_trade_no)
  WHERE provider_trade_no IS NOT NULL AND provider_trade_no <> '';

COMMENT ON TYPE payment_provider IS '支付渠道枚举（目前仅 alipay；可扩展 wxpay 等）。';
COMMENT ON TYPE payment_order_status IS '支付订单状态枚举（created创建、paying支付中、succeeded成功、closed已关单、failed失败、refunded已退款）。';

COMMENT ON TABLE payment_orders IS '支付订单（用于积分套餐充值；对接三方支付的业务订单源）。';
COMMENT ON COLUMN payment_orders.id IS '支付订单ID（UUID）。';
COMMENT ON COLUMN payment_orders.user_id IS '下单用户ID。';
COMMENT ON COLUMN payment_orders.provider IS '支付渠道（当前 alipay）。';
COMMENT ON COLUMN payment_orders.status IS '订单状态。';
COMMENT ON COLUMN payment_orders.credit_package_id IS '购买的积分套餐ID（credit_packages）。';
COMMENT ON COLUMN payment_orders.out_trade_no IS '商户订单号（全局唯一；用于支付宝 out_trade_no）。';
COMMENT ON COLUMN payment_orders.amount_fen IS '订单金额（分；整数，避免浮点误差）。';
COMMENT ON COLUMN payment_orders.currency IS '币种（默认 CNY）。';
COMMENT ON COLUMN payment_orders.subject IS '订单标题（用于支付宝展示）。';
COMMENT ON COLUMN payment_orders.body IS '订单描述（可选）。';
COMMENT ON COLUMN payment_orders.client_ip IS '客户端IP（可选）。';
COMMENT ON COLUMN payment_orders.user_agent IS '客户端UA（可选）。';
COMMENT ON COLUMN payment_orders.return_url IS '同步跳转地址（H5 支付可选；最终结果以异步通知为准）。';
COMMENT ON COLUMN payment_orders.notify_url IS '异步通知地址（可选；通常使用服务端统一配置）。';
COMMENT ON COLUMN payment_orders.provider_trade_no IS '三方交易号（支付宝 trade_no；支付成功后才有）。';
COMMENT ON COLUMN payment_orders.provider_buyer_id IS '三方买家标识（如支付宝 buyer_id，可选）。';
COMMENT ON COLUMN payment_orders.provider_seller_id IS '三方卖家标识（如支付宝 seller_id，可选）。';
COMMENT ON COLUMN payment_orders.provider_app_id IS '三方应用ID（如支付宝 app_id，可选）。';
COMMENT ON COLUMN payment_orders.provider_request IS '创建支付请求参数（JSON，便于审计/排错）。';
COMMENT ON COLUMN payment_orders.provider_response IS '创建支付响应/回执（JSON，便于审计/排错）。';
COMMENT ON COLUMN payment_orders.created_at IS '创建时间。';
COMMENT ON COLUMN payment_orders.updated_at IS '更新时间。';
COMMENT ON COLUMN payment_orders.expires_at IS '过期时间（超时未支付可据此关单）。';
COMMENT ON COLUMN payment_orders.paid_at IS '支付成功时间（本系统记录）。';
COMMENT ON COLUMN payment_orders.closed_at IS '关单时间（本系统记录）。';

