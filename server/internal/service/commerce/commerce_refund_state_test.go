package commerce

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type refundTestTransport func(*http.Request) (*http.Response, error)

func (f refundTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWechatRefundProcessingIsNotFinalSuccess(t *testing.T) {
	key := mustTestRSAPrivateKey(t)
	privateKey := encodeTestPrivateKeyPEM(t, key)
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	cfg := paymentProviderConfig{Code: "wechat_pay", MchId: "merchant", MerchantSerialNo: "serial", MerchantPrivateKey: privateKey, PlatformPublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicKey}))}
	body := `{"refund_id":"wx-refund","out_refund_no":"refund-0123456789","transaction_id":"trade","out_trade_no":"order","status":"PROCESSING","amount":{"refund":100,"total":500,"currency":"CNY"}}`
	signature, err := signSHA256WithRSA(privateKey, "1779012000\nnonce\n"+body+"\n")
	if err != nil {
		t.Fatal(err)
	}
	original := paymentProviderHTTPClient
	paymentProviderHTTPClient = &http.Client{Transport: refundTestTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Wechatpay-Timestamp": {"1779012000"}, "Wechatpay-Nonce": {"nonce"}, "Wechatpay-Signature": {signature}}}, nil
	})}
	t.Cleanup(func() { paymentProviderHTTPClient = original })
	result, err := refundPaymentProvider(context.Background(), cfg, paymentProviderRefundRequest{OrderNo: "order", RefundNo: "refund-0123456789", ProviderTradeNo: "trade", AmountCents: 100, OrderAmountCents: 500, Currency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != commerceRefundProcessing {
		t.Fatalf("signed PROCESSING response finalized: %+v", result)
	}
}

func TestWechatRefundResponseStatesAndIdentity(t *testing.T) {
	for _, status := range []string{"PROCESSING", "SUCCESS", "CLOSED", "ABNORMAL"} {
		t.Run(status, func(t *testing.T) {
			body := fmt.Sprintf(`{"refund_id":"wx-refund","out_refund_no":"refund","transaction_id":"trade","out_trade_no":"order","status":%q,"success_time":"2026-09-27T12:00:00+08:00","amount":{"refund":100,"total":500,"currency":"CNY"}}`, status)
			result, err := parseWechatPayRefundResponse([]byte(body), false)
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != strings.ToLower(status) {
				t.Fatalf("unexpected state: %+v", result)
			}
			plan := commerceRefundPlan{Id: "refund", OrderNo: "order", Provider: "wechat_pay", ProviderTradeNo: "trade", AmountCents: 100, OrderAmountCents: 500, Currency: "CNY"}
			if err := validateRefundResult(plan, result); err != nil {
				t.Fatal(err)
			}
			for _, mutate := range []func(*paymentProviderRefundResult){
				func(r *paymentProviderRefundResult) { r.RefundNo = "another-refund" },
				func(r *paymentProviderRefundResult) { r.OrderNo = "another-order" },
				func(r *paymentProviderRefundResult) { r.ProviderTradeNo = "another-trade" },
				func(r *paymentProviderRefundResult) { r.AmountCents++ },
				func(r *paymentProviderRefundResult) { r.OrderAmountCents++ },
				func(r *paymentProviderRefundResult) { r.Currency = "USD" },
				func(r *paymentProviderRefundResult) { r.ProviderRefundNo = "" },
			} {
				changed := result
				mutate(&changed)
				if err := validateRefundResult(plan, changed); err == nil {
					t.Fatalf("accepted mismatched refund: %+v", changed)
				}
			}
		})
	}
	for _, body := range []string{
		`{}`, `{"status":"UNKNOWN"}`, `{"status":"SUCCESS"}`, `not-json`,
		`{"refund_id":"wx-refund","out_refund_no":"refund","transaction_id":"trade","out_trade_no":"order","status":"SUCCESS","amount":{"refund":100,"total":500,"currency":"CNY"}}`,
	} {
		if _, err := parseWechatPayRefundResponse([]byte(body), false); err == nil {
			t.Fatalf("accepted invalid response: %s", body)
		}
	}
}

func TestRefundStateNeverRegressesOnRepeatedOrOutOfOrderResults(t *testing.T) {
	for _, test := range []struct{ current, incoming, expected string }{
		{"pending", "processing", "processing"}, {"pending", "success", "success"},
		{"processing", "abnormal", "abnormal"}, {"abnormal", "processing", "abnormal"},
		{"abnormal", "success", "success"}, {"abnormal", "closed", "closed"},
		{"success", "processing", "success"}, {"success", "abnormal", "success"}, {"success", "success", "success"},
		{"closed", "processing", "closed"}, {"closed", "abnormal", "closed"}, {"closed", "success", "closed"},
	} {
		status, err := nextCommerceRefundStatus(test.current, test.incoming)
		if err != nil || status != test.expected {
			t.Fatalf("%+v got %q, %v", test, status, err)
		}
	}
	if _, err := nextCommerceRefundStatus("pending", "unknown"); err == nil {
		t.Fatal("accepted unknown provider state")
	}
}

func TestWechatRefundNotificationUsesRefundStatusAndCNY(t *testing.T) {
	body := []byte(`{"mchid":"merchant","refund_id":"wx-refund","out_refund_no":"refund","transaction_id":"trade","out_trade_no":"order","refund_status":"SUCCESS","success_time":"2026-09-27T12:00:00+08:00","amount":{"refund":100,"total":500}}`)
	result, err := parseWechatRefundNotification(paymentProviderConfig{MchId: "merchant"}, "REFUND.SUCCESS", body)
	if err != nil || result.Status != "success" || result.MerchantID != "merchant" || result.Currency != "CNY" || result.SuccessAt.Hour() != 4 {
		t.Fatalf("unexpected notification result: %+v, %v", result, err)
	}
	for _, test := range []struct{ merchant, event string }{{"other", "REFUND.SUCCESS"}, {"merchant", "REFUND.CLOSED"}} {
		if _, err := parseWechatRefundNotification(paymentProviderConfig{MchId: test.merchant}, test.event, body); err == nil {
			t.Fatalf("accepted mismatched merchant/event: %+v", test)
		}
	}
}

func TestWechatRefundQueryUsesOriginalRefundNumberAndValidSignature(t *testing.T) {
	key := mustTestRSAPrivateKey(t)
	privateKey := encodeTestPrivateKeyPEM(t, key)
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	cfg := paymentProviderConfig{Code: "wechat_pay", MchId: "merchant", MerchantSerialNo: "serial", MerchantPrivateKey: privateKey, PlatformPublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicKey}))}
	body := `{"refund_id":"wx-refund","out_refund_no":"original-refund","transaction_id":"trade","out_trade_no":"order","status":"SUCCESS","success_time":"2026-09-27T12:00:00+08:00","amount":{"refund":100,"total":500,"currency":"CNY"}}`
	signature, err := signSHA256WithRSA(privateKey, "1779012000\nnonce\n"+body+"\n")
	if err != nil {
		t.Fatal(err)
	}
	original := paymentProviderHTTPClient
	t.Cleanup(func() { paymentProviderHTTPClient = original })
	for _, valid := range []bool{true, false} {
		paymentProviderHTTPClient = &http.Client{Transport: refundTestTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method != http.MethodGet || r.URL.Path != "/v3/refund/domestic/refunds/original-refund" || r.Header.Get("Authorization") == "" {
				t.Fatalf("unexpected refund query %s %s", r.Method, r.URL.Path)
			}
			responseBody := body
			if !valid {
				responseBody = strings.ReplaceAll(body, "SUCCESS", "PROCESSING")
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(responseBody)), Header: http.Header{"Wechatpay-Timestamp": {"1779012000"}, "Wechatpay-Nonce": {"nonce"}, "Wechatpay-Signature": {signature}}}, nil
		})}
		result, err := queryWechatPayRefund(context.Background(), cfg, "original-refund")
		if valid && (err != nil || result.Status != commerceRefundSuccess || result.RefundNo != "original-refund") {
			t.Fatalf("valid query: %+v, %v", result, err)
		}
		if !valid && err == nil {
			t.Fatal("accepted tampered refund response")
		}
	}
	cfg.PlatformPublicKey = ""
	if _, err := queryWechatPayRefund(context.Background(), cfg, "original-refund"); err == nil {
		t.Fatal("refund query accepted missing platform public key")
	}
	if _, err := refundPaymentProvider(context.Background(), cfg, paymentProviderRefundRequest{RefundNo: "original-refund"}); err == nil {
		t.Fatal("refund creation accepted missing platform public key")
	}
}

func TestRefundQueryBackoff(t *testing.T) {
	now := time.Now()
	for _, test := range []struct{ age, delay time.Duration }{
		{0, time.Minute}, {4 * time.Minute, time.Minute}, {5 * time.Minute, 5 * time.Minute},
		{30 * time.Minute, 10 * time.Minute}, {3 * time.Hour, 30 * time.Minute},
	} {
		if actual := refundQueryDelay(now.Add(-test.age), now); actual != test.delay {
			t.Fatalf("age=%v got %v, want %v", test.age, actual, test.delay)
		}
	}
}
