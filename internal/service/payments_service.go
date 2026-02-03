package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const alipayReconcileMinAgeDefault = 2 * time.Minute

type PaymentsService struct {
	repo PaymentRepo

	alipayCfg     AlipayConfig
	alipaySigner  *alipaySigner
	alipayInitErr error
}

type noopPaymentRepo struct{}

func (noopPaymentRepo) CreateCreditPackageTopupOrder(ctx context.Context, userID string, creditPackageID string, outTradeNo string, returnURL string, notifyURL string, providerAppID string, clientIP *string, userAgent *string, expiresAt time.Time) (PaymentOrder, error) {
	return PaymentOrder{}, errors.New("payment repo not configured")
}
func (noopPaymentRepo) SetOrderAlipayWapInitiated(ctx context.Context, orderID string, providerRequest json.RawMessage, paymentURL string) error {
	return errors.New("payment repo not configured")
}
func (noopPaymentRepo) SetOrderAlipayPageInitiated(ctx context.Context, orderID string, providerRequest json.RawMessage, paymentURL string) error {
	return errors.New("payment repo not configured")
}
func (noopPaymentRepo) GetOrderByOutTradeNoForUser(ctx context.Context, userID string, outTradeNo string) (PaymentOrder, bool, error) {
	return PaymentOrder{}, false, errors.New("payment repo not configured")
}
func (noopPaymentRepo) GetOrderByOutTradeNo(ctx context.Context, outTradeNo string) (PaymentOrder, bool, error) {
	return PaymentOrder{}, false, errors.New("payment repo not configured")
}
func (noopPaymentRepo) InsertAlipayNotify(ctx context.Context, n AlipayNotifyRecord) (string, error) {
	return "", errors.New("payment repo not configured")
}
func (noopPaymentRepo) MarkAlipayNotifyProcessed(ctx context.Context, notifyID string, processedAt time.Time, processingError *string) error {
	return errors.New("payment repo not configured")
}
func (noopPaymentRepo) ApplyAlipayTradeSuccess(ctx context.Context, outTradeNo string, tradeNo string, buyerID string, sellerID string, appID string, totalAmountFen int, paidAt *time.Time) (bool, error) {
	return false, errors.New("payment repo not configured")
}
func (noopPaymentRepo) ListPendingOrdersForAlipayReconcile(ctx context.Context, limit int, minAge time.Duration) ([]PaymentOrder, error) {
	return nil, errors.New("payment repo not configured")
}
func (noopPaymentRepo) SetOrderAlipayTradeQueryResponse(ctx context.Context, outTradeNo string, providerResponse json.RawMessage, queriedAt time.Time) error {
	return errors.New("payment repo not configured")
}
func (noopPaymentRepo) MarkOrderClosedByOutTradeNo(ctx context.Context, outTradeNo string, closedAt time.Time) error {
	return errors.New("payment repo not configured")
}

func NewPaymentsService(repo PaymentRepo, alipayCfg AlipayConfig) *PaymentsService {
	if repo == nil {
		repo = noopPaymentRepo{}
	}

	svc := &PaymentsService{
		repo:      repo,
		alipayCfg: alipayCfg,
	}

	privateKeyPEM := strings.TrimSpace(alipayCfg.PrivateKeyPEM)
	publicKeyPEM := strings.TrimSpace(alipayCfg.PublicKeyPEM)
	if privateKeyPEM != "" && publicKeyPEM != "" {
		signer, err := newAlipaySigner(privateKeyPEM, publicKeyPEM)
		if err != nil {
			svc.alipayInitErr = err
		} else {
			svc.alipaySigner = signer
		}
	}
	return svc
}

func (s *PaymentsService) CreateAlipayWapOrder(ctx context.Context, userID string, creditPackageID string, clientIP *string, userAgent *string, returnURLOverride *string) (CreateAlipayWapOrderResult, error) {
	res, err := s.createAlipayOrder(ctx, "wap", userID, creditPackageID, clientIP, userAgent, returnURLOverride)
	if err != nil {
		return CreateAlipayWapOrderResult{}, err
	}
	return CreateAlipayWapOrderResult{Order: res.Order, PaymentURL: res.PaymentURL}, nil
}

func (s *PaymentsService) CreateAlipayPageOrder(ctx context.Context, userID string, creditPackageID string, clientIP *string, userAgent *string, returnURLOverride *string) (CreateAlipayPageOrderResult, error) {
	res, err := s.createAlipayOrder(ctx, "page", userID, creditPackageID, clientIP, userAgent, returnURLOverride)
	if err != nil {
		return CreateAlipayPageOrderResult{}, err
	}
	return CreateAlipayPageOrderResult{Order: res.Order, PaymentURL: res.PaymentURL}, nil
}

type createAlipayOrderResult struct {
	Order      PaymentOrder
	PaymentURL string
}

func (s *PaymentsService) createAlipayOrder(ctx context.Context, tradeType string, userID string, creditPackageID string, clientIP *string, userAgent *string, returnURLOverride *string) (createAlipayOrderResult, error) {
	userID = strings.TrimSpace(userID)
	creditPackageID = strings.TrimSpace(creditPackageID)
	if userID == "" {
		return createAlipayOrderResult{}, errors.New("user_id is required")
	}
	if creditPackageID == "" {
		return createAlipayOrderResult{}, errors.New("credit_package_id is required")
	}

	notifyURL := strings.TrimSpace(s.alipayCfg.NotifyURL)
	if notifyURL == "" {
		return createAlipayOrderResult{}, errors.New("ALIPAY_NOTIFY_URL is required")
	}

	returnURL := strings.TrimSpace(s.alipayCfg.ReturnURL)
	if returnURLOverride != nil {
		v := strings.TrimSpace(*returnURLOverride)
		if v != "" {
			returnURL = v
		}
	}
	if returnURL != "" {
		if _, err := url.Parse(returnURL); err != nil {
			return createAlipayOrderResult{}, errors.New("invalid return_url")
		}
	}

	outTradeNo, err := generateOutTradeNo(time.Now())
	if err != nil {
		return createAlipayOrderResult{}, err
	}
	expiresAt := time.Now().Add(30 * time.Minute)

	order, err := s.repo.CreateCreditPackageTopupOrder(
		ctx,
		userID,
		creditPackageID,
		outTradeNo,
		returnURL,
		notifyURL,
		strings.TrimSpace(s.alipayCfg.AppID),
		clientIP,
		userAgent,
		expiresAt,
	)
	if err != nil {
		return createAlipayOrderResult{}, err
	}

	paymentURL, providerRequest, err := s.buildAlipayPaymentURL(tradeType, order, notifyURL, returnURL)
	if err != nil {
		return createAlipayOrderResult{}, err
	}

	switch tradeType {
	case "wap":
		if err := s.repo.SetOrderAlipayWapInitiated(ctx, order.ID, providerRequest, paymentURL); err != nil {
			return createAlipayOrderResult{}, err
		}
	case "page":
		if err := s.repo.SetOrderAlipayPageInitiated(ctx, order.ID, providerRequest, paymentURL); err != nil {
			return createAlipayOrderResult{}, err
		}
	default:
		return createAlipayOrderResult{}, errors.New("unsupported alipay trade type")
	}

	return createAlipayOrderResult{Order: order, PaymentURL: paymentURL}, nil
}

func (s *PaymentsService) buildAlipayPaymentURL(tradeType string, order PaymentOrder, notifyURL string, returnURL string) (paymentURL string, providerRequest json.RawMessage, err error) {
	if s.alipayInitErr != nil {
		return "", nil, fmt.Errorf("alipay key config error: %w", s.alipayInitErr)
	}
	if s.alipaySigner == nil {
		return "", nil, errors.New("alipay keys are not configured (check ALIPAY_PUBLIC_KEY_PEM and ALIPAY_PRIVATE_KEY_PEM)")
	}
	appID := strings.TrimSpace(s.alipayCfg.AppID)
	if appID == "" {
		return "", nil, errors.New("ALIPAY_APP_ID is required")
	}

	gateway := strings.TrimSpace(s.alipayCfg.GatewayURL)
	if gateway == "" {
		gateway = "https://openapi.alipay.com/gateway.do"
	}

	var method string
	var productCode string
	switch tradeType {
	case "wap":
		method = "alipay.trade.wap.pay"
		productCode = "QUICK_WAP_WAY"
	case "page":
		method = "alipay.trade.page.pay"
		productCode = "FAST_INSTANT_TRADE_PAY"
	default:
		return "", nil, errors.New("unsupported alipay trade type")
	}

	totalAmountYuan := formatFenToYuan(order.AmountFen)
	bizContent := map[string]any{
		"out_trade_no": order.OutTradeNo,
		"total_amount": totalAmountYuan,
		"subject":      order.Subject,
		"product_code": productCode,
	}
	if !order.ExpiresAt.IsZero() {
		bizContent["time_expire"] = alipayFormatTimestamp(order.ExpiresAt)
	}
	bizContentJSON, err := json.Marshal(bizContent)
	if err != nil {
		return "", nil, err
	}

	now := time.Now()
	params := map[string]string{
		"app_id":      appID,
		"method":      method,
		"format":      "JSON",
		"charset":     "utf-8",
		"sign_type":   "RSA2",
		"timestamp":   alipayFormatTimestamp(now),
		"version":     "1.0",
		"notify_url":  strings.TrimSpace(notifyURL),
		"biz_content": string(bizContentJSON),
		"qr_pay_mode": "3",
	}
	if v := strings.TrimSpace(returnURL); v != "" {
		params["return_url"] = v
	}

	baseString := alipayCanonicalStringFromMap(params, map[string]bool{"sign": true})
	signature, err := alipaySignRSA2(s.alipaySigner.privateKey, baseString)
	if err != nil {
		return "", nil, err
	}
	params["sign"] = signature

	paymentURL, err = alipayBuildGatewayURL(gateway, params)
	if err != nil {
		return "", nil, err
	}

	// Store request params excluding the signature for easier troubleshooting.
	providerRequestMap := map[string]any{}
	for k, v := range params {
		if k == "sign" {
			continue
		}
		providerRequestMap[k] = v
	}
	providerRequest, err = json.Marshal(providerRequestMap)
	if err != nil {
		return "", nil, err
	}
	return paymentURL, providerRequest, nil
}

func (s *PaymentsService) HandleAlipayNotify(ctx context.Context, form url.Values) (HandleAlipayNotifyResult, error) {
	if s.alipayInitErr != nil {
		return HandleAlipayNotifyResult{Ack: "failure"}, fmt.Errorf("alipay key config error: %w", s.alipayInitErr)
	}
	if s.alipaySigner == nil {
		return HandleAlipayNotifyResult{Ack: "failure"}, errors.New("alipay keys are not configured (check ALIPAY_PUBLIC_KEY_PEM and ALIPAY_PRIVATE_KEY_PEM)")
	}

	outTradeNo := strings.TrimSpace(form.Get("out_trade_no"))
	tradeNo := strings.TrimSpace(form.Get("trade_no"))
	notifyID := strings.TrimSpace(form.Get("notify_id"))
	notifyType := strings.TrimSpace(form.Get("notify_type"))
	notifyTimeStr := strings.TrimSpace(form.Get("notify_time"))
	tradeStatus := strings.TrimSpace(form.Get("trade_status"))
	sellerID := strings.TrimSpace(form.Get("seller_id"))
	buyerID := strings.TrimSpace(form.Get("buyer_id"))
	appID := strings.TrimSpace(form.Get("app_id"))
	signType := strings.TrimSpace(form.Get("sign_type"))
	sign := strings.TrimSpace(form.Get("sign"))

	slog.Info(
		"alipay notify parsed",
		"out_trade_no", outTradeNo,
		"trade_status", tradeStatus,
		"notify_id", notifyID,
		"notify_type", notifyType,
		"trade_no", tradeNo,
		"app_id", appID,
		"sign_type", signType,
		"has_sign", sign != "",
	)

	var notifyTime *time.Time
	if notifyTimeStr != "" {
		if t, err := time.ParseInLocation(alipayTimestampLayout, notifyTimeStr, time.Local); err == nil {
			notifyTime = &t
		}
	}

	totalAmountFen := parseOptionalYuanFen(form.Get("total_amount"))
	receiptAmountFen := parseOptionalYuanFen(form.Get("receipt_amount"))
	buyerPayAmountFen := parseOptionalYuanFen(form.Get("buyer_pay_amount"))

	canonical := alipayCanonicalStringFromValues(form, map[string]bool{"sign": true, "sign_type": true})
	slog.Debug(
		"alipay notify signature debug",
		"out_trade_no", outTradeNo,
		"notify_id", notifyID,
		"sign_type", signType,
		"canonical_len", len(canonical),
		"sign_len", len(sign),
		"sign_prefix", prefix(sign, 12),
	)
	isSignatureValid := signType == "RSA2" && alipayVerifyRSA2(s.alipaySigner.publicKey, canonical, sign)

	payload, _ := json.Marshal(form)
	rec := AlipayNotifyRecord{
		OutTradeNo:        outTradeNo,
		TradeNo:           tradeNo,
		NotifyID:          notifyID,
		NotifyType:        notifyType,
		NotifyTime:        notifyTime,
		TradeStatus:       tradeStatus,
		TotalAmountFen:    totalAmountFen,
		ReceiptAmountFen:  receiptAmountFen,
		BuyerPayAmountFen: buyerPayAmountFen,
		SellerID:          sellerID,
		BuyerID:           buyerID,
		AppID:             appID,
		SignType:          signType,
		Sign:              sign,
		IsSignatureValid:  isSignatureValid,
		Payload:           payload,
	}

	notifyRecordID, err := s.repo.InsertAlipayNotify(ctx, rec)
	if err != nil {
		slog.Error("alipay notify store failed", "out_trade_no", outTradeNo, "notify_id", notifyID, "err", err)
		return HandleAlipayNotifyResult{Ack: "failure"}, err
	}

	slog.Info("alipay notify stored", "notify_record_id", notifyRecordID, "out_trade_no", outTradeNo, "notify_id", notifyID, "signature_valid", isSignatureValid)

	processedAt := time.Now()
	if !isSignatureValid {
		msg := "invalid signature"
		_ = s.repo.MarkAlipayNotifyProcessed(ctx, notifyRecordID, processedAt, &msg)
		slog.Warn("alipay notify reject invalid signature", "notify_record_id", notifyRecordID, "out_trade_no", outTradeNo, "notify_id", notifyID)
		return HandleAlipayNotifyResult{Ack: "failure"}, nil
	}
	if strings.TrimSpace(s.alipayCfg.AppID) != "" && appID != "" && strings.TrimSpace(s.alipayCfg.AppID) != appID {
		msg := "app_id mismatch"
		_ = s.repo.MarkAlipayNotifyProcessed(ctx, notifyRecordID, processedAt, &msg)
		slog.Warn(
			"alipay notify reject app_id mismatch",
			"notify_record_id", notifyRecordID,
			"out_trade_no", outTradeNo,
			"notify_id", notifyID,
			"expected_app_id", strings.TrimSpace(s.alipayCfg.AppID),
			"got_app_id", appID,
		)
		return HandleAlipayNotifyResult{Ack: "failure"}, nil
	}

	switch tradeStatus {
	case "TRADE_SUCCESS", "TRADE_FINISHED":
		totalFen := 0
		if totalAmountFen != nil {
			totalFen = *totalAmountFen
		}
		credited, applyErr := s.repo.ApplyAlipayTradeSuccess(ctx, outTradeNo, tradeNo, buyerID, sellerID, appID, totalFen, notifyTime)
		if applyErr != nil {
			msg := applyErr.Error()
			_ = s.repo.MarkAlipayNotifyProcessed(ctx, notifyRecordID, processedAt, &msg)
			slog.Error("alipay notify apply trade success failed", "notify_record_id", notifyRecordID, "out_trade_no", outTradeNo, "notify_id", notifyID, "err", applyErr)
			return HandleAlipayNotifyResult{Ack: "failure"}, nil
		}
		_ = s.repo.MarkAlipayNotifyProcessed(ctx, notifyRecordID, processedAt, nil)
		slog.Info("alipay notify applied trade success", "notify_record_id", notifyRecordID, "out_trade_no", outTradeNo, "notify_id", notifyID, "credited", credited)
		return HandleAlipayNotifyResult{Ack: "success"}, nil
	default:
		_ = s.repo.MarkAlipayNotifyProcessed(ctx, notifyRecordID, processedAt, nil)
		slog.Info("alipay notify processed non-success", "notify_record_id", notifyRecordID, "out_trade_no", outTradeNo, "notify_id", notifyID, "trade_status", tradeStatus)
		return HandleAlipayNotifyResult{Ack: "success"}, nil
	}
}

func (s *PaymentsService) RunAlipayReconcileLoop(ctx context.Context) {
	if !s.alipayCfg.ReconcileEnabled {
		return
	}

	interval := s.alipayCfg.ReconcileInterval
	if interval <= 0 {
		interval = time.Minute
	}
	limit := s.alipayCfg.ReconcileLimit
	if limit <= 0 {
		limit = 10
	}

	slog.Info("alipay reconcile started", "interval", interval.String(), "limit", limit)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("alipay reconcile stopped", "err", ctx.Err())
			return
		case <-ticker.C:
			s.reconcileAlipayPendingOrdersOnce(ctx, limit)
		}
	}
}

func (s *PaymentsService) reconcileAlipayPendingOrdersOnce(ctx context.Context, limit int) {
	if s.alipayInitErr != nil {
		slog.Warn("alipay reconcile skipped", "reason", "alipay_init_error", "err", s.alipayInitErr)
		return
	}
	if s.alipaySigner == nil {
		slog.Warn("alipay reconcile skipped", "reason", "missing_keys")
		return
	}

	tickCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	orders, err := s.repo.ListPendingOrdersForAlipayReconcile(tickCtx, limit, alipayReconcileMinAgeDefault)
	if err != nil {
		slog.Error("alipay reconcile list pending failed", "err", err)
		return
	}
	if len(orders) == 0 {
		slog.Info("alipay reconcile tick", "pending", 0)
		return
	}
	slog.Info("alipay reconcile tick", "pending", len(orders))

	for _, o := range orders {
		qCtx, qCancel := context.WithTimeout(tickCtx, 8*time.Second)
		res, raw, err := s.alipayTradeQuery(qCtx, o.OutTradeNo)
		qCancel()
		if err != nil {
			slog.Error("alipay reconcile query failed", "out_trade_no", o.OutTradeNo, "err", err)
			continue
		}

		if len(raw) > 0 {
			_ = s.repo.SetOrderAlipayTradeQueryResponse(tickCtx, o.OutTradeNo, raw, time.Now())
		}

		switch res.TradeStatus {
		case "TRADE_SUCCESS", "TRADE_FINISHED":
			totalFen := 0
			if res.TotalAmountFen != nil {
				totalFen = *res.TotalAmountFen
			}
			credited, applyErr := s.repo.ApplyAlipayTradeSuccess(
				tickCtx,
				o.OutTradeNo,
				res.TradeNo,
				res.BuyerID,
				res.SellerID,
				res.AppID,
				totalFen,
				res.PaidAt,
			)
			if applyErr != nil {
				slog.Error("alipay reconcile apply failed", "out_trade_no", o.OutTradeNo, "trade_no", res.TradeNo, "err", applyErr)
				continue
			}
			slog.Info("alipay reconcile applied", "out_trade_no", o.OutTradeNo, "trade_no", res.TradeNo, "credited", credited)
		case "TRADE_CLOSED":
			if err := s.repo.MarkOrderClosedByOutTradeNo(tickCtx, o.OutTradeNo, time.Now()); err != nil {
				slog.Error("alipay reconcile mark closed failed", "out_trade_no", o.OutTradeNo, "err", err)
				continue
			}
			slog.Info("alipay reconcile marked closed", "out_trade_no", o.OutTradeNo)
		case "WAIT_BUYER_PAY":
			slog.Info("alipay reconcile still waiting", "out_trade_no", o.OutTradeNo)
		default:
			slog.Warn("alipay reconcile unknown status", "out_trade_no", o.OutTradeNo, "trade_status", res.TradeStatus)
		}
	}
}

func prefix(s string, n int) string {
	s = strings.TrimSpace(s)
	if s == "" || n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	return s[:n]
}

type alipayTradeQueryResult struct {
	TradeStatus     string
	OutTradeNo      string
	TradeNo         string
	TotalAmountFen  *int
	BuyerID         string
	SellerID        string
	AppID           string
	PaidAt          *time.Time
	ResponseCode    string
	ResponseMessage string
	SubCode         string
	SubMessage      string
}

type alipayTradeQueryEnvelope struct {
	Response alipayTradeQueryResponse `json:"alipay_trade_query_response"`
	Sign     string                   `json:"sign"`
}

type alipayTradeQueryResponse struct {
	Code        string `json:"code"`
	Msg         string `json:"msg"`
	SubCode     string `json:"sub_code"`
	SubMsg      string `json:"sub_msg"`
	TradeStatus string `json:"trade_status"`

	OutTradeNo string `json:"out_trade_no"`
	TradeNo    string `json:"trade_no"`

	TotalAmount string `json:"total_amount"`
	BuyerUserID string `json:"buyer_user_id"`
	SellerID    string `json:"seller_id"`
	SendPayDate string `json:"send_pay_date"`
	AuthAppID   string `json:"auth_app_id"`
}

func (s *PaymentsService) alipayTradeQuery(ctx context.Context, outTradeNo string) (alipayTradeQueryResult, json.RawMessage, error) {
	outTradeNo = strings.TrimSpace(outTradeNo)
	if outTradeNo == "" {
		return alipayTradeQueryResult{}, nil, errors.New("out_trade_no is required")
	}
	if s.alipayInitErr != nil {
		return alipayTradeQueryResult{}, nil, fmt.Errorf("alipay key config error: %w", s.alipayInitErr)
	}
	if s.alipaySigner == nil {
		return alipayTradeQueryResult{}, nil, errors.New("alipay keys are not configured")
	}

	gateway := strings.TrimSpace(s.alipayCfg.GatewayURL)
	if gateway == "" {
		gateway = "https://openapi.alipay.com/gateway.do"
	}
	appID := strings.TrimSpace(s.alipayCfg.AppID)
	if appID == "" {
		return alipayTradeQueryResult{}, nil, errors.New("ALIPAY_APP_ID is required")
	}

	bizContentJSON, err := json.Marshal(map[string]any{
		"out_trade_no": outTradeNo,
	})
	if err != nil {
		return alipayTradeQueryResult{}, nil, err
	}

	params := map[string]string{
		"app_id":      appID,
		"method":      "alipay.trade.query",
		"format":      "JSON",
		"charset":     "utf-8",
		"sign_type":   "RSA2",
		"timestamp":   alipayFormatTimestamp(time.Now()),
		"version":     "1.0",
		"biz_content": string(bizContentJSON),
	}

	baseString := alipayCanonicalStringFromMap(params, map[string]bool{"sign": true})
	signature, err := alipaySignRSA2(s.alipaySigner.privateKey, baseString)
	if err != nil {
		return alipayTradeQueryResult{}, nil, err
	}
	params["sign"] = signature

	u, err := alipayBuildGatewayURL(gateway, params)
	if err != nil {
		return alipayTradeQueryResult{}, nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return alipayTradeQueryResult{}, nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return alipayTradeQueryResult{}, nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return alipayTradeQueryResult{}, nil, err
	}
	raw := json.RawMessage(body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return alipayTradeQueryResult{}, raw, fmt.Errorf("alipay gateway http status %d", resp.StatusCode)
	}

	var env alipayTradeQueryEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return alipayTradeQueryResult{}, raw, fmt.Errorf("decode alipay response: %w", err)
	}

	r := env.Response
	result := alipayTradeQueryResult{
		TradeStatus:     strings.TrimSpace(r.TradeStatus),
		OutTradeNo:      strings.TrimSpace(r.OutTradeNo),
		TradeNo:         strings.TrimSpace(r.TradeNo),
		TotalAmountFen:  parseOptionalYuanFen(r.TotalAmount),
		BuyerID:         strings.TrimSpace(r.BuyerUserID),
		SellerID:        strings.TrimSpace(r.SellerID),
		AppID:           strings.TrimSpace(r.AuthAppID),
		ResponseCode:    strings.TrimSpace(r.Code),
		ResponseMessage: strings.TrimSpace(r.Msg),
		SubCode:         strings.TrimSpace(r.SubCode),
		SubMessage:      strings.TrimSpace(r.SubMsg),
	}
	if result.AppID == "" {
		result.AppID = appID
	}
	if strings.TrimSpace(r.SendPayDate) != "" {
		if t, err := time.ParseInLocation(alipayTimestampLayout, r.SendPayDate, time.Local); err == nil {
			result.PaidAt = &t
		}
	}

	if result.ResponseCode != "10000" {
		return result, raw, fmt.Errorf("alipay query failed code=%s msg=%s sub_code=%s sub_msg=%s", result.ResponseCode, result.ResponseMessage, result.SubCode, result.SubMessage)
	}

	return result, raw, nil
}

func (s *PaymentsService) GetOrderByOutTradeNo(ctx context.Context, userID string, outTradeNo string) (PaymentOrder, error) {
	userID = strings.TrimSpace(userID)
	outTradeNo = strings.TrimSpace(outTradeNo)
	if userID == "" {
		return PaymentOrder{}, errors.New("user_id is required")
	}
	if outTradeNo == "" {
		return PaymentOrder{}, errors.New("out_trade_no is required")
	}

	order, ok, err := s.repo.GetOrderByOutTradeNoForUser(ctx, userID, outTradeNo)
	if err != nil {
		return PaymentOrder{}, err
	}
	if !ok {
		return PaymentOrder{}, errors.New("order not found")
	}
	return order, nil
}

func generateOutTradeNo(now time.Time) (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	// Alipay out_trade_no: 64 chars max; letters/numbers/underscore recommended.
	return fmt.Sprintf("IF%s%s", now.UTC().Format("20060102150405"), strings.ToUpper(hex.EncodeToString(b[:]))), nil
}

func formatFenToYuan(fen int) string {
	if fen < 0 {
		fen = -fen
	}
	return fmt.Sprintf("%d.%02d", fen/100, fen%100)
}

func parseOptionalYuanFen(v string) *int {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	n, err := parseYuanToFen(v)
	if err != nil {
		return nil
	}
	return &n
}

func parseYuanToFen(v string) (int, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, errors.New("amount is empty")
	}
	if strings.HasPrefix(v, "-") {
		return 0, errors.New("amount must be positive")
	}
	whole, frac, ok := strings.Cut(v, ".")
	if !ok {
		whole = v
		frac = ""
	}
	whole = strings.TrimSpace(whole)
	frac = strings.TrimSpace(frac)
	if whole == "" {
		whole = "0"
	}
	if len(frac) > 2 {
		return 0, errors.New("too many decimal places")
	}
	if len(frac) == 1 {
		frac += "0"
	}
	if len(frac) == 0 {
		frac = "00"
	}

	var yuan int
	for _, ch := range whole {
		if ch < '0' || ch > '9' {
			return 0, errors.New("invalid amount")
		}
		yuan = yuan*10 + int(ch-'0')
	}
	var fenPart int
	for _, ch := range frac {
		if ch < '0' || ch > '9' {
			return 0, errors.New("invalid amount")
		}
		fenPart = fenPart*10 + int(ch-'0')
	}
	return yuan*100 + fenPart, nil
}
