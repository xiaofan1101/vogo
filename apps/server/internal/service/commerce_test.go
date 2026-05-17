package service

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestCommerceOrderNoIsDeterministicAndTenantAware(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		t.Assert(buildCommerceOrderNo("tenant_a", now, 42), "ORD20260517101112TENANTA42")
		t.Assert(buildCommerceOrderNo("tenant-a", now, 7), "ORD20260517101112TENANTA7")
	})
}

func TestNormalizePaymentCallbackKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		key, err := normalizePaymentCallbackKey(" MockPay ", " TRADE-001 ")
		t.AssertNil(err)
		t.Assert(key, "mockpay:TRADE-001")

		_, err = normalizePaymentCallbackKey("", "TRADE-001")
		t.AssertNE(err, nil)

		_, err = normalizePaymentCallbackKey("mockpay", "")
		t.AssertNE(err, nil)
	})
}

func TestCalculateOrderAmountCents(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		amount, err := calculateOrderAmountCents(9900, 3)
		t.AssertNil(err)
		t.Assert(amount, int64(29_700))

		_, err = calculateOrderAmountCents(9900, 0)
		t.AssertNE(err, nil)

		_, err = calculateOrderAmountCents(-1, 1)
		t.AssertNE(err, nil)
	})
}

func TestPaymentCallbackSignatureVerification(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		payload := paymentCallbackSignPayload{
			AmountCents:     9900,
			Nonce:           "n-1",
			OrderId:         "order-1",
			Provider:        "mockpay",
			ProviderTradeNo: "trade-1",
			Timestamp:       "2026-05-17T10:00:00Z",
		}
		signature := signPaymentCallback("secret", payload)

		t.Assert(verifyPaymentCallbackSignature("secret", payload, signature), true)
		t.Assert(verifyPaymentCallbackSignature("secret", payload, "bad-signature"), false)
		t.Assert(verifyPaymentCallbackSignature("", payload, signature), false)
	})
}
