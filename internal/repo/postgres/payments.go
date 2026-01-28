package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PaymentRepo struct {
	pool *pgxpool.Pool
}

func (r *PaymentRepo) ListPendingOrdersForAlipayReconcile(ctx context.Context, limit int, minAge time.Duration) ([]service.PaymentOrder, error) {
	if limit <= 0 {
		return nil, nil
	}
	if limit > 200 {
		limit = 200
	}
	if minAge <= 0 {
		minAge = 2 * time.Minute
	}

	const q = `
SELECT
  po.id::text,
  po.user_id::text,
  po.provider::text,
  po.status::text,
  po.credit_package_id::text,
  po.out_trade_no,
  po.amount_fen,
  po.currency,
  po.subject,
  po.provider_trade_no,
  cp.credits,
  cp.price_yuan,
  po.created_at,
  po.updated_at,
  coalesce(po.expires_at, po.created_at + interval '30 minute'),
  po.paid_at,
  po.closed_at
FROM payment_orders po
JOIN credit_packages cp ON cp.id = po.credit_package_id
WHERE po.provider = 'alipay'::payment_provider
  AND po.status IN ('created'::payment_order_status, 'paying'::payment_order_status)
  AND po.created_at <= now() - ($2::int * interval '1 second')
  -- We intentionally do NOT filter by expires_at here:
  -- if the user paid but notify was missed, the order may already be "expired" locally
  -- while the trade is still success at Alipay. We'll confirm via alipay.trade.query.
  AND po.created_at >= now() - interval '7 day'
ORDER BY po.created_at ASC, po.id ASC
LIMIT $1
`
	rows, err := r.pool.Query(ctx, q, limit, int(minAge.Seconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]service.PaymentOrder, 0, limit)
	for rows.Next() {
		var o service.PaymentOrder
		var createdAt time.Time
		var updatedAt time.Time
		var expiresAt time.Time
		if err := rows.Scan(
			&o.ID,
			&o.UserID,
			&o.Provider,
			&o.Status,
			&o.CreditPackageID,
			&o.OutTradeNo,
			&o.AmountFen,
			&o.Currency,
			&o.Subject,
			&o.ProviderTradeNo,
			&o.PackageCredits,
			&o.PackagePriceYuan,
			&createdAt,
			&updatedAt,
			&expiresAt,
			&o.PaidAt,
			&o.ClosedAt,
		); err != nil {
			return nil, err
		}
		o.CreatedAt = createdAt
		o.UpdatedAt = updatedAt
		o.ExpiresAt = expiresAt
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *PaymentRepo) SetOrderAlipayTradeQueryResponse(ctx context.Context, outTradeNo string, providerResponse json.RawMessage, queriedAt time.Time) error {
	outTradeNo = strings.TrimSpace(outTradeNo)
	if outTradeNo == "" {
		return errors.New("out_trade_no is required")
	}
	if len(providerResponse) == 0 {
		providerResponse = json.RawMessage(`{}`)
	}

	const q = `
UPDATE payment_orders
SET
  provider_response = coalesce(provider_response, '{}'::jsonb)
    || jsonb_build_object('alipay_trade_query_response', $2::jsonb, 'alipay_trade_query_at', $3::timestamptz),
  updated_at = now()
WHERE out_trade_no = $1
`
	_, err := r.pool.Exec(ctx, q, outTradeNo, jsonbParam(providerResponse), queriedAt)
	return err
}

func (r *PaymentRepo) MarkOrderClosedByOutTradeNo(ctx context.Context, outTradeNo string, closedAt time.Time) error {
	outTradeNo = strings.TrimSpace(outTradeNo)
	if outTradeNo == "" {
		return errors.New("out_trade_no is required")
	}

	const q = `
UPDATE payment_orders
SET
  status = 'closed'::payment_order_status,
  closed_at = coalesce(closed_at, $2::timestamptz),
  updated_at = now()
WHERE out_trade_no = $1
  AND status IN ('created'::payment_order_status, 'paying'::payment_order_status)
`
	_, err := r.pool.Exec(ctx, q, outTradeNo, closedAt)
	return err
}

func (r *PaymentRepo) CreateCreditPackageTopupOrder(
	ctx context.Context,
	userID string,
	creditPackageID string,
	outTradeNo string,
	returnURL string,
	notifyURL string,
	providerAppID string,
	clientIP *string,
	userAgent *string,
	expiresAt time.Time,
) (service.PaymentOrder, error) {
	userID = strings.TrimSpace(userID)
	creditPackageID = strings.TrimSpace(creditPackageID)
	outTradeNo = strings.TrimSpace(outTradeNo)
	returnURL = strings.TrimSpace(returnURL)
	notifyURL = strings.TrimSpace(notifyURL)
	providerAppID = strings.TrimSpace(providerAppID)

	if userID == "" {
		return service.PaymentOrder{}, errors.New("user_id is required")
	}
	if creditPackageID == "" {
		return service.PaymentOrder{}, errors.New("credit_package_id is required")
	}
	if outTradeNo == "" {
		return service.PaymentOrder{}, errors.New("out_trade_no is required")
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return service.PaymentOrder{}, err
	}
	defer tx.Rollback(ctx)

	var credits int
	var priceYuan int
	const qPkg = `
SELECT credits, price_yuan
FROM credit_packages
WHERE id = $1::uuid AND is_active = true
`
	if err := tx.QueryRow(ctx, qPkg, creditPackageID).Scan(&credits, &priceYuan); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.PaymentOrder{}, errors.New("credit package not found")
		}
		return service.PaymentOrder{}, err
	}

	amountFen := priceYuan * 100
	subject := fmt.Sprintf("InspoFlow 积分充值（%d积分）", credits)

	const qInsert = `
INSERT INTO payment_orders (
  user_id,
  provider,
  status,
  credit_package_id,
  out_trade_no,
  amount_fen,
  currency,
  subject,
  client_ip,
  user_agent,
  return_url,
  notify_url,
  provider_app_id,
  expires_at
)
VALUES (
  $1::uuid,
  'alipay'::payment_provider,
  'created'::payment_order_status,
  $2::uuid,
  $3,
  $4,
  'CNY',
  $5,
  $6::inet,
  $7,
  nullif($8, ''),
  nullif($9, ''),
  nullif($10, ''),
  $11::timestamptz
)
RETURNING
  id::text,
  user_id::text,
  provider::text,
  status::text,
  credit_package_id::text,
  out_trade_no,
  amount_fen,
  currency,
  subject,
  provider_trade_no,
  created_at,
  updated_at,
  expires_at,
  paid_at,
  closed_at
`

	var o service.PaymentOrder
	var createdAt time.Time
	var updatedAt time.Time
	var expiresAtDB time.Time
	if err := tx.QueryRow(
		ctx,
		qInsert,
		userID,
		creditPackageID,
		outTradeNo,
		amountFen,
		subject,
		clientIP,
		userAgent,
		returnURL,
		notifyURL,
		providerAppID,
		expiresAt,
	).Scan(
		&o.ID,
		&o.UserID,
		&o.Provider,
		&o.Status,
		&o.CreditPackageID,
		&o.OutTradeNo,
		&o.AmountFen,
		&o.Currency,
		&o.Subject,
		&o.ProviderTradeNo,
		&createdAt,
		&updatedAt,
		&expiresAtDB,
		&o.PaidAt,
		&o.ClosedAt,
	); err != nil {
		return service.PaymentOrder{}, err
	}

	o.CreatedAt = createdAt
	o.UpdatedAt = updatedAt
	o.ExpiresAt = expiresAtDB
	o.PackageCredits = credits
	o.PackagePriceYuan = priceYuan

	if err := tx.Commit(ctx); err != nil {
		return service.PaymentOrder{}, err
	}
	return o, nil
}

func (r *PaymentRepo) SetOrderAlipayWapInitiated(ctx context.Context, orderID string, providerRequest json.RawMessage, paymentURL string) error {
	return r.setOrderAlipayInitiated(ctx, orderID, providerRequest, paymentURL, "wap")
}

func (r *PaymentRepo) SetOrderAlipayPageInitiated(ctx context.Context, orderID string, providerRequest json.RawMessage, paymentURL string) error {
	return r.setOrderAlipayInitiated(ctx, orderID, providerRequest, paymentURL, "page")
}

func (r *PaymentRepo) setOrderAlipayInitiated(ctx context.Context, orderID string, providerRequest json.RawMessage, paymentURL string, tradeType string) error {
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return errors.New("order_id is required")
	}
	paymentURL = strings.TrimSpace(paymentURL)
	if paymentURL == "" {
		return errors.New("payment_url is required")
	}
	tradeType = strings.TrimSpace(tradeType)
	if tradeType == "" {
		tradeType = "unknown"
	}
	if len(providerRequest) == 0 {
		providerRequest = json.RawMessage(`{}`)
	}

	const q = `
UPDATE payment_orders
SET
  status = 'paying'::payment_order_status,
  provider_request = $2::jsonb,
  provider_response = jsonb_build_object('payment_url', $3::text, 'trade_type', $4::text),
  updated_at = now()
WHERE id = $1::uuid
`
	_, err := r.pool.Exec(ctx, q, orderID, jsonbParam(providerRequest), paymentURL, tradeType)
	return err
}

func (r *PaymentRepo) GetOrderByOutTradeNoForUser(ctx context.Context, userID string, outTradeNo string) (service.PaymentOrder, bool, error) {
	userID = strings.TrimSpace(userID)
	outTradeNo = strings.TrimSpace(outTradeNo)
	if userID == "" || outTradeNo == "" {
		return service.PaymentOrder{}, false, nil
	}
	return r.getOrder(ctx, "WHERE po.user_id = $1::uuid AND po.out_trade_no = $2", []any{userID, outTradeNo})
}

func (r *PaymentRepo) GetOrderByOutTradeNo(ctx context.Context, outTradeNo string) (service.PaymentOrder, bool, error) {
	outTradeNo = strings.TrimSpace(outTradeNo)
	if outTradeNo == "" {
		return service.PaymentOrder{}, false, nil
	}
	return r.getOrder(ctx, "WHERE po.out_trade_no = $1", []any{outTradeNo})
}

func (r *PaymentRepo) getOrder(ctx context.Context, whereClause string, args []any) (service.PaymentOrder, bool, error) {
	const qBase = `
SELECT
  po.id::text,
  po.user_id::text,
  po.provider::text,
  po.status::text,
  po.credit_package_id::text,
  po.out_trade_no,
  po.amount_fen,
  po.currency,
  po.subject,
  po.provider_trade_no,
  cp.credits,
  cp.price_yuan,
  po.created_at,
  po.updated_at,
  coalesce(po.expires_at, po.created_at + interval '30 minute'),
  po.paid_at,
  po.closed_at
FROM payment_orders po
JOIN credit_packages cp ON cp.id = po.credit_package_id
`
	q := qBase + "\n" + whereClause

	var o service.PaymentOrder
	var createdAt time.Time
	var updatedAt time.Time
	var expiresAt time.Time
	if err := r.pool.QueryRow(ctx, q, args...).Scan(
		&o.ID,
		&o.UserID,
		&o.Provider,
		&o.Status,
		&o.CreditPackageID,
		&o.OutTradeNo,
		&o.AmountFen,
		&o.Currency,
		&o.Subject,
		&o.ProviderTradeNo,
		&o.PackageCredits,
		&o.PackagePriceYuan,
		&createdAt,
		&updatedAt,
		&expiresAt,
		&o.PaidAt,
		&o.ClosedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.PaymentOrder{}, false, nil
		}
		return service.PaymentOrder{}, false, err
	}
	o.CreatedAt = createdAt
	o.UpdatedAt = updatedAt
	o.ExpiresAt = expiresAt
	return o, true, nil
}

func (r *PaymentRepo) InsertAlipayNotify(ctx context.Context, n service.AlipayNotifyRecord) (string, error) {
	outTradeNo := strings.TrimSpace(n.OutTradeNo)
	if outTradeNo == "" {
		return "", errors.New("out_trade_no is required")
	}

	var paymentOrderID *string
	const qOrder = `
SELECT id::text
FROM payment_orders
WHERE out_trade_no = $1
`
	var oid string
	if err := r.pool.QueryRow(ctx, qOrder, outTradeNo).Scan(&oid); err == nil {
		paymentOrderID = &oid
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	if len(n.Payload) == 0 {
		n.Payload = json.RawMessage(`{}`)
	}

	const qInsert = `
INSERT INTO alipay_notifies (
  payment_order_id,
  out_trade_no,
  trade_no,
  notify_id,
  notify_type,
  notify_time,
  trade_status,
  total_amount_fen,
  receipt_amount_fen,
  buyer_pay_amount_fen,
  seller_id,
  buyer_id,
  app_id,
  sign_type,
  sign,
  is_signature_valid,
  payload
)
VALUES (
  $1::uuid,
  $2,
  nullif($3, ''),
  nullif($4, ''),
  nullif($5, ''),
  $6::timestamptz,
  nullif($7, ''),
  $8,
  $9,
  $10,
  nullif($11, ''),
  nullif($12, ''),
  nullif($13, ''),
  nullif($14, ''),
  nullif($15, ''),
  $16,
  $17::jsonb
)
RETURNING id::text
`
	var id string
	if err := r.pool.QueryRow(
		ctx,
		qInsert,
		paymentOrderID,
		outTradeNo,
		n.TradeNo,
		n.NotifyID,
		n.NotifyType,
		n.NotifyTime,
		n.TradeStatus,
		n.TotalAmountFen,
		n.ReceiptAmountFen,
		n.BuyerPayAmountFen,
		n.SellerID,
		n.BuyerID,
		n.AppID,
		n.SignType,
		n.Sign,
		n.IsSignatureValid,
		jsonbParam(n.Payload),
	).Scan(&id); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.TrimSpace(n.NotifyID) != "" {
			const qGet = `SELECT id::text FROM alipay_notifies WHERE notify_id = $1`
			if err := r.pool.QueryRow(ctx, qGet, n.NotifyID).Scan(&id); err != nil {
				return "", err
			}
			return id, nil
		}
		return "", err
	}
	return id, nil
}

func (r *PaymentRepo) MarkAlipayNotifyProcessed(ctx context.Context, notifyID string, processedAt time.Time, processingError *string) error {
	notifyID = strings.TrimSpace(notifyID)
	if notifyID == "" {
		return errors.New("notify_id is required")
	}

	const q = `
UPDATE alipay_notifies
SET
  processed_at = $2::timestamptz,
  processing_error = $3,
  received_at = coalesce(received_at, now())
WHERE id = $1::uuid
`
	_, err := r.pool.Exec(ctx, q, notifyID, processedAt, processingError)
	return err
}

func (r *PaymentRepo) ApplyAlipayTradeSuccess(
	ctx context.Context,
	outTradeNo string,
	tradeNo string,
	buyerID string,
	sellerID string,
	appID string,
	totalAmountFen int,
	paidAt *time.Time,
) (credited bool, err error) {
	outTradeNo = strings.TrimSpace(outTradeNo)
	tradeNo = strings.TrimSpace(tradeNo)
	if outTradeNo == "" {
		return false, errors.New("out_trade_no is required")
	}
	if tradeNo == "" {
		return false, errors.New("trade_no is required")
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var orderID string
	var userID string
	var status string
	var amountFen int
	var packageCredits int

	const qOrder = `
SELECT
  po.id::text,
  po.user_id::text,
  po.status::text,
  po.amount_fen,
  cp.credits
FROM payment_orders po
JOIN credit_packages cp ON cp.id = po.credit_package_id
WHERE po.out_trade_no = $1
FOR UPDATE
`
	if err := tx.QueryRow(ctx, qOrder, outTradeNo).Scan(&orderID, &userID, &status, &amountFen, &packageCredits); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, errors.New("order not found")
		}
		return false, err
	}

	if totalAmountFen > 0 && totalAmountFen != amountFen {
		return false, fmt.Errorf("amount mismatch: expected %d, got %d", amountFen, totalAmountFen)
	}

	paidAtValue := time.Now()
	if paidAt != nil && !paidAt.IsZero() {
		paidAtValue = *paidAt
	}

	const qUpdateOrder = `
UPDATE payment_orders
SET
  status = 'succeeded'::payment_order_status,
  provider_trade_no = nullif($2, ''),
  provider_buyer_id = nullif($3, ''),
  provider_seller_id = nullif($4, ''),
  provider_app_id = nullif($5, ''),
  paid_at = coalesce(paid_at, $6::timestamptz),
  updated_at = now()
WHERE id = $1::uuid
`
	if _, err := tx.Exec(ctx, qUpdateOrder, orderID, tradeNo, buyerID, sellerID, appID, paidAtValue); err != nil {
		return false, err
	}

	idempotencyKey := fmt.Sprintf("payment:alipay:%s", outTradeNo)
	memo := fmt.Sprintf("Alipay topup: %d credits", packageCredits)
	meta, _ := json.Marshal(map[string]any{
		"provider":     "alipay",
		"out_trade_no": outTradeNo,
		"trade_no":     tradeNo,
	})

	const qCredit = `
WITH ins AS (
  INSERT INTO credit_ledger (user_id, kind, delta_credits, idempotency_key, memo, metadata)
  VALUES ($1::uuid, 'earn', $2, $3, $4, $5::jsonb)
  ON CONFLICT (idempotency_key) DO NOTHING
  RETURNING id
)
UPDATE users
SET credits_balance = credits_balance + $2
WHERE id = $1::uuid AND EXISTS (SELECT 1 FROM ins)
`
	cmd, err := tx.Exec(ctx, qCredit, userID, packageCredits, idempotencyKey, memo, jsonbBytesParam(meta))
	if err != nil {
		return false, err
	}
	credited = cmd.RowsAffected() > 0

	_ = status
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return credited, nil
}
