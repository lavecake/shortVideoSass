package handlers

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/reqctx"
	"inspoflow/internal/service"
)

type PaymentService interface {
	CreateAlipayWapOrder(ctx context.Context, userID string, creditPackageID string, clientIP *string, userAgent *string, returnURLOverride *string) (service.CreateAlipayWapOrderResult, error)
	CreateAlipayPageOrder(ctx context.Context, userID string, creditPackageID string, clientIP *string, userAgent *string, returnURLOverride *string) (service.CreateAlipayPageOrderResult, error)
	HandleAlipayNotify(ctx context.Context, form url.Values) (service.HandleAlipayNotifyResult, error)
	GetOrderByOutTradeNo(ctx context.Context, userID string, outTradeNo string) (service.PaymentOrder, error)
}

type PaymentHandler struct {
	svc PaymentService
}

func NewPaymentHandler(svc PaymentService) *PaymentHandler {
	return &PaymentHandler{svc: svc}
}

type CreateAlipayOrderRequest struct {
	CreditPackageID string  `json:"credit_package_id"`
	ReturnURL       *string `json:"return_url,omitempty"`
}

type PaymentOrderDTO struct {
	ID              string  `json:"id"`
	OutTradeNo      string  `json:"out_trade_no"`
	Status          string  `json:"status"`
	CreditPackageID string  `json:"credit_package_id"`
	PackageCredits  int     `json:"package_credits"`
	PriceYuan       int     `json:"price_yuan"`
	AmountFen       int     `json:"amount_fen"`
	Currency        string  `json:"currency"`
	Provider        string  `json:"provider"`
	ProviderTradeNo *string `json:"provider_trade_no,omitempty"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
	ExpiresAt       string  `json:"expires_at"`
	PaidAt          *string `json:"paid_at,omitempty"`
	ClosedAt        *string `json:"closed_at,omitempty"`
}

func mapPaymentOrder(o service.PaymentOrder) PaymentOrderDTO {
	dto := PaymentOrderDTO{
		ID:              o.ID,
		OutTradeNo:      o.OutTradeNo,
		Status:          o.Status,
		CreditPackageID: o.CreditPackageID,
		PackageCredits:  o.PackageCredits,
		PriceYuan:       o.PackagePriceYuan,
		AmountFen:       o.AmountFen,
		Currency:        o.Currency,
		Provider:        o.Provider,
		ProviderTradeNo: o.ProviderTradeNo,
		CreatedAt:       o.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:       o.UpdatedAt.UTC().Format(time.RFC3339),
		ExpiresAt:       o.ExpiresAt.UTC().Format(time.RFC3339),
	}
	if o.PaidAt != nil {
		v := o.PaidAt.UTC().Format(time.RFC3339)
		dto.PaidAt = &v
	}
	if o.ClosedAt != nil {
		v := o.ClosedAt.UTC().Format(time.RFC3339)
		dto.ClosedAt = &v
	}
	return dto
}

func (h *PaymentHandler) V1CreateAlipayWapOrder(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

	var req CreateAlipayOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	clientIP, userAgent := clientIPUserAgent(r)
	res, err := h.svc.CreateAlipayWapOrder(r.Context(), userID, req.CreditPackageID, clientIP, userAgent, req.ReturnURL)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	response.Created(w, map[string]any{
		"order":       mapPaymentOrder(res.Order),
		"payment_url": res.PaymentURL,
	})
}

func (h *PaymentHandler) V1CreateAlipayPageOrder(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

	var req CreateAlipayOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	clientIP, userAgent := clientIPUserAgent(r)
	res, err := h.svc.CreateAlipayPageOrder(r.Context(), userID, req.CreditPackageID, clientIP, userAgent, req.ReturnURL)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	response.Created(w, map[string]any{
		"order":       mapPaymentOrder(res.Order),
		"payment_url": res.PaymentURL,
	})
}

func (h *PaymentHandler) V1GetOrderByOutTradeNo(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	outTradeNo := r.PathValue("outTradeNo")
	if strings.TrimSpace(outTradeNo) == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing outTradeNo")
		return
	}

	order, err := h.svc.GetOrderByOutTradeNo(r.Context(), userID, outTradeNo)
	if err != nil {
		response.Err(w, http.StatusNotFound, "not_found", err.Error())
		return
	}

	response.OK(w, map[string]any{
		"order": mapPaymentOrder(order),
	})
}

func (h *PaymentHandler) V1AlipayNotify(w http.ResponseWriter, r *http.Request) {
	// Alipay requires plain text body: "success" or "failure".
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	start := time.Now()
	requestID, _ := reqctx.RequestIDFromContext(r.Context())

	if err := r.ParseForm(); err != nil {
		slog.Warn("alipay notify parse form failed", "request_id", requestID, "remote", strings.TrimSpace(r.RemoteAddr), "err", err)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("failure"))
		return
	}

	outTradeNo := strings.TrimSpace(r.PostForm.Get("out_trade_no"))
	tradeNo := strings.TrimSpace(r.PostForm.Get("trade_no"))
	notifyID := strings.TrimSpace(r.PostForm.Get("notify_id"))
	tradeStatus := strings.TrimSpace(r.PostForm.Get("trade_status"))
	appID := strings.TrimSpace(r.PostForm.Get("app_id"))
	signType := strings.TrimSpace(r.PostForm.Get("sign_type"))
	slog.Info(
		"alipay notify received",
		"request_id", requestID,
		"remote", strings.TrimSpace(r.RemoteAddr),
		"out_trade_no", outTradeNo,
		"trade_status", tradeStatus,
		"notify_id", notifyID,
		"trade_no", tradeNo,
		"app_id", appID,
		"sign_type", signType,
	)

	res, err := h.svc.HandleAlipayNotify(r.Context(), r.PostForm)
	if err != nil {
		slog.Error("alipay notify handle failed", "request_id", requestID, "out_trade_no", outTradeNo, "notify_id", notifyID, "err", err, "took_ms", time.Since(start).Milliseconds())
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("failure"))
		return
	}

	slog.Info("alipay notify done", "request_id", requestID, "ack", res.Ack, "out_trade_no", outTradeNo, "notify_id", notifyID, "took_ms", time.Since(start).Milliseconds())

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(res.Ack))
}

func clientIPUserAgent(r *http.Request) (*string, *string) {
	var ipStr string
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		ipStr = strings.TrimSpace(parts[0])
	} else {
		host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
		if err == nil && host != "" {
			ipStr = host
		} else {
			ipStr = strings.TrimSpace(r.RemoteAddr)
		}
	}
	if ip := net.ParseIP(ipStr); ip == nil {
		ipStr = ""
	}

	var userAgent *string
	if ua := strings.TrimSpace(r.UserAgent()); ua != "" {
		userAgent = &ua
	}

	if ipStr == "" {
		return nil, userAgent
	}
	return &ipStr, userAgent
}
