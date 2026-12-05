package commerce

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	commerceRefundPending    = "pending"
	commerceRefundProcessing = "processing"
	commerceRefundSuccess    = "success"
	commerceRefundClosed     = "closed"
	commerceRefundAbnormal   = "abnormal"
)

type paymentProviderRefundResult struct {
	Status, RefundNo, ProviderRefundNo, OrderNo, ProviderTradeNo, Currency, MerchantID string
	AmountCents, OrderAmountCents                                                      int64
	SuccessAt                                                                          time.Time
}

func successfulRefundResult(req paymentProviderRefundRequest) paymentProviderRefundResult {
	return paymentProviderRefundResult{Status: commerceRefundSuccess, RefundNo: req.RefundNo, OrderNo: req.OrderNo, ProviderTradeNo: req.ProviderTradeNo, Currency: req.Currency, AmountCents: req.AmountCents, OrderAmountCents: req.OrderAmountCents, SuccessAt: time.Now().UTC()}
}

// Both API responses and decrypted notifications must bind to the exact local
// refund before any state is changed. A valid signature is not a success status.
func parseWechatPayRefundResponse(body []byte, notification bool) (paymentProviderRefundResult, error) {
	var raw struct {
		Status           string `json:"status"`
		RefundStatus     string `json:"refund_status"`
		RefundNo         string `json:"out_refund_no"`
		ProviderRefundNo string `json:"refund_id"`
		OrderNo          string `json:"out_trade_no"`
		ProviderTradeNo  string `json:"transaction_id"`
		MerchantID       string `json:"mchid"`
		SuccessTime      string `json:"success_time"`
		Amount           struct {
			Refund   int64  `json:"refund"`
			Total    int64  `json:"total"`
			Currency string `json:"currency"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return paymentProviderRefundResult{}, paymentProviderRemoteError("commerce.wechat_refund_response_invalid")
	}
	status := raw.Status
	if notification {
		status = raw.RefundStatus
	}
	switch status {
	case "PROCESSING", "SUCCESS", "CLOSED", "ABNORMAL":
	default:
		return paymentProviderRefundResult{}, paymentProviderRemoteError("commerce.wechat_refund_status_invalid")
	}
	if raw.RefundNo == "" || raw.ProviderRefundNo == "" || raw.OrderNo == "" || raw.ProviderTradeNo == "" || raw.Amount.Refund <= 0 || raw.Amount.Total < raw.Amount.Refund {
		return paymentProviderRefundResult{}, paymentProviderRemoteError("commerce.wechat_refund_response_incomplete")
	}
	// Refund notifications do not include amount.currency; this merchant API only
	// supports CNY. Query/create responses explicitly carry that currency.
	if notification {
		raw.Amount.Currency = "CNY"
	}
	if raw.Amount.Currency != "CNY" {
		return paymentProviderRefundResult{}, paymentProviderRemoteError("commerce.wechat_refund_currency_invalid")
	}
	result := paymentProviderRefundResult{Status: strings.ToLower(status), RefundNo: raw.RefundNo, ProviderRefundNo: raw.ProviderRefundNo, OrderNo: raw.OrderNo, ProviderTradeNo: raw.ProviderTradeNo, Currency: raw.Amount.Currency, AmountCents: raw.Amount.Refund, OrderAmountCents: raw.Amount.Total, MerchantID: raw.MerchantID}
	if status == "SUCCESS" {
		parsed, err := time.Parse(time.RFC3339, raw.SuccessTime)
		if err != nil {
			return paymentProviderRefundResult{}, paymentProviderRemoteError("commerce.wechat_refund_success_time_invalid")
		}
		result.SuccessAt = parsed.UTC()
	}
	return result, nil
}

func validateRefundResult(plan commerceRefundPlan, result paymentProviderRefundResult) error {
	if result.RefundNo != plan.Id || result.OrderNo != plan.OrderNo || result.ProviderTradeNo != plan.ProviderTradeNo || result.AmountCents != plan.AmountCents || result.OrderAmountCents != plan.OrderAmountCents || result.Currency != normalizeCommerceCurrency(plan.Currency) {
		return paymentProviderRemoteError("commerce.refund_result_mismatch")
	}
	if plan.Provider == "wechat_pay" && result.ProviderRefundNo == "" {
		return paymentProviderRemoteError("commerce.wechat_refund_no_missing")
	}
	if result.Status == commerceRefundSuccess && result.SuccessAt.IsZero() {
		return paymentProviderRemoteError("commerce.refund_success_time_missing")
	}
	return nil
}

func parseWechatRefundNotification(cfg paymentProviderConfig, event string, body []byte) (paymentProviderRefundResult, error) {
	result, err := parseWechatPayRefundResponse(body, true)
	if err != nil {
		return paymentProviderRefundResult{}, err
	}
	if result.MerchantID != cfg.MchId || "REFUND."+strings.ToUpper(result.Status) != event {
		return paymentProviderRefundResult{}, paymentProviderRemoteError("commerce.wechat_refund_notify_mismatch")
	}
	return result, nil
}

func nextCommerceRefundStatus(current, incoming string) (string, error) {
	switch incoming {
	case commerceRefundProcessing, commerceRefundSuccess, commerceRefundClosed, commerceRefundAbnormal:
	default:
		return "", paymentProviderRemoteError("commerce.refund_status_invalid")
	}
	// Terminal states are absorbing; delayed notifications and queries cannot
	// reopen them or release/reserve the amount for a second time.
	if current == commerceRefundSuccess || current == commerceRefundClosed {
		return current, nil
	}
	if current == commerceRefundAbnormal && incoming == commerceRefundProcessing {
		return current, nil
	}
	return incoming, nil
}

func buildWechatPayRefundQueryRequest(cfg paymentProviderConfig, refundNo string) (paymentProviderHTTPRequest, error) {
	baseURL, err := wechatPayBaseURL(cfg)
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	canonicalURL := "/v3/refund/domestic/refunds/" + url.PathEscape(refundNo)
	authorization, err := buildWechatPayAuthorization(cfg, http.MethodGet, canonicalURL, "", newPaymentProviderNonce(), strconv.FormatInt(time.Now().Unix(), 10))
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	return paymentProviderHTTPRequest{Method: http.MethodGet, Url: baseURL + canonicalURL, Authorization: authorization}, nil
}

func queryWechatPayRefund(ctx context.Context, cfg paymentProviderConfig, refundNo string) (paymentProviderRefundResult, error) {
	if strings.TrimSpace(cfg.PlatformPublicKey) == "" {
		return paymentProviderRefundResult{}, paymentProviderConfigError("commerce.wechat_pay_platform_key_missing")
	}
	req, err := buildWechatPayRefundQueryRequest(cfg, refundNo)
	if err != nil {
		return paymentProviderRefundResult{}, err
	}
	resp, err := doPaymentProviderHTTPRequest(ctx, req)
	if err != nil {
		return paymentProviderRefundResult{}, err
	}
	if err = verifyWechatPayResponse(cfg, resp); err != nil {
		return paymentProviderRefundResult{}, err
	}
	return parseWechatPayRefundResponse(resp.Body, false)
}
