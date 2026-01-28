package service

import (
	"context"
	"encoding/json"
	"time"
)

type PaymentOrder struct {
	ID               string
	UserID           string
	Provider         string
	Status           string
	CreditPackageID  string
	OutTradeNo       string
	AmountFen        int
	Currency         string
	Subject          string
	ProviderTradeNo  *string
	PackageCredits   int
	PackagePriceYuan int
	CreatedAt        time.Time
	UpdatedAt        time.Time
	ExpiresAt        time.Time
	PaidAt           *time.Time
	ClosedAt         *time.Time
}

type AlipayConfig struct {
	AppID         string
	PrivateKeyPEM string
	PublicKeyPEM  string
	GatewayURL    string
	NotifyURL     string
	ReturnURL     string

	ReconcileEnabled  bool
	ReconcileInterval time.Duration
	ReconcileLimit    int
}

type AlipayNotifyRecord struct {
	OutTradeNo        string
	TradeNo           string
	NotifyID          string
	NotifyType        string
	NotifyTime        *time.Time
	TradeStatus       string
	TotalAmountFen    *int
	ReceiptAmountFen  *int
	BuyerPayAmountFen *int
	SellerID          string
	BuyerID           string
	AppID             string
	SignType          string
	Sign              string
	IsSignatureValid  bool
	Payload           json.RawMessage
}

type PaymentRepo interface {
	CreateCreditPackageTopupOrder(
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
	) (PaymentOrder, error)
	SetOrderAlipayWapInitiated(ctx context.Context, orderID string, providerRequest json.RawMessage, paymentURL string) error
	SetOrderAlipayPageInitiated(ctx context.Context, orderID string, providerRequest json.RawMessage, paymentURL string) error
	GetOrderByOutTradeNoForUser(ctx context.Context, userID string, outTradeNo string) (PaymentOrder, bool, error)
	GetOrderByOutTradeNo(ctx context.Context, outTradeNo string) (PaymentOrder, bool, error)
	InsertAlipayNotify(ctx context.Context, n AlipayNotifyRecord) (string, error)
	MarkAlipayNotifyProcessed(ctx context.Context, notifyID string, processedAt time.Time, processingError *string) error
	ApplyAlipayTradeSuccess(
		ctx context.Context,
		outTradeNo string,
		tradeNo string,
		buyerID string,
		sellerID string,
		appID string,
		totalAmountFen int,
		paidAt *time.Time,
	) (credited bool, err error)

	ListPendingOrdersForAlipayReconcile(ctx context.Context, limit int, minAge time.Duration) ([]PaymentOrder, error)
	SetOrderAlipayTradeQueryResponse(ctx context.Context, outTradeNo string, providerResponse json.RawMessage, queriedAt time.Time) error
	MarkOrderClosedByOutTradeNo(ctx context.Context, outTradeNo string, closedAt time.Time) error
}

type CreateAlipayWapOrderResult struct {
	Order      PaymentOrder
	PaymentURL string
}

type CreateAlipayPageOrderResult struct {
	Order      PaymentOrder
	PaymentURL string
}

type HandleAlipayNotifyResult struct {
	Ack string
}
