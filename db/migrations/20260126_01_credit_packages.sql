-- Create credit packages table (积分套餐) and seed defaults (idempotent).

CREATE TABLE IF NOT EXISTS credit_packages (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  credits int NOT NULL CHECK (credits > 0),
  price_yuan int NOT NULL CHECK (price_yuan > 0),
  sort_index int NOT NULL DEFAULT 0,
  is_active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (credits)
);

CREATE INDEX IF NOT EXISTS credit_packages_active_sort_idx
  ON credit_packages (is_active, sort_index);

INSERT INTO credit_packages (credits, price_yuan, sort_index, is_active)
VALUES
  (500, 50, 10, true),
  (800, 80, 20, true),
  (1000, 100, 30, true),
  (2250, 225, 40, true),
  (5000, 500, 50, true),
  (8800, 880, 60, true)
ON CONFLICT (credits) DO UPDATE
SET
  price_yuan = EXCLUDED.price_yuan,
  sort_index = EXCLUDED.sort_index,
  is_active = EXCLUDED.is_active,
  updated_at = now();

COMMENT ON TABLE credit_packages IS '积分充值套餐（用于客户端展示、下单与计费映射）。';
COMMENT ON COLUMN credit_packages.id IS '套餐ID（UUID）。';
COMMENT ON COLUMN credit_packages.credits IS '积分数量（正整数；全局唯一）。';
COMMENT ON COLUMN credit_packages.price_yuan IS '售价（人民币：元；整数）。';
COMMENT ON COLUMN credit_packages.sort_index IS '排序（数值越小越靠前）。';
COMMENT ON COLUMN credit_packages.is_active IS '是否上架/可购买。';
COMMENT ON COLUMN credit_packages.created_at IS '创建时间。';
COMMENT ON COLUMN credit_packages.updated_at IS '更新时间（变更/同步时更新）。';
