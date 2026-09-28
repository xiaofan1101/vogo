package commerce

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestBuildWechatPayAuthorization(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		privateKey := mustTestRSAPrivateKey(t)
		cfg := paymentProviderConfig{
			MchId:              "1900000001",
			MerchantSerialNo:   "SERIAL_NO",
			MerchantPrivateKey: encodeTestPrivateKeyPEM(t, privateKey),
		}

		auth, err := buildWechatPayAuthorization(
			cfg,
			"GET",
			"/v3/pay/transactions/out-trade-no/ORD001?mchid=1900000001",
			"",
			"nonce-1",
			"1779012000",
		)
		gt.AssertNil(err)
		gt.Assert(strings.HasPrefix(auth, "WECHATPAY2-SHA256-RSA2048 "), true)
		gt.Assert(strings.Contains(auth, `mchid="1900000001"`), true)
		gt.Assert(strings.Contains(auth, `serial_no="SERIAL_NO"`), true)
		gt.Assert(strings.Contains(auth, `nonce_str="nonce-1"`), true)
		gt.Assert(strings.Contains(auth, `timestamp="1779012000"`), true)
		gt.Assert(strings.Contains(auth, `signature="`), true)
	})
}

func TestBuildWechatPayRefundRequest(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		privateKey := mustTestRSAPrivateKey(t)
		cfg := paymentProviderConfig{
			BaseUrl:            "https://api.mch.weixin.qq.com",
			MchId:              "1900000001",
			MerchantSerialNo:   "SERIAL_NO",
			MerchantPrivateKey: encodeTestPrivateKeyPEM(t, privateKey),
		}

		req, err := buildWechatPayRefundRequest(cfg, paymentProviderRefundRequest{
			AmountCents:      100,
			OrderAmountCents: 500,
			OrderNo:          "ORD001",
			RefundNo:         "RF001",
			Reason:           "测试退款",
			ProviderTradeNo:  "WX123",
			Currency:         "CNY",
			Nonce:            "nonce-1",
			Timestamp:        "1779012000",
		})
		gt.AssertNil(err)
		gt.Assert(req.Method, "POST")
		gt.Assert(req.Url, "https://api.mch.weixin.qq.com/v3/refund/domestic/refunds")
		gt.Assert(strings.Contains(req.Body, `"out_trade_no":"ORD001"`), true)
		gt.Assert(strings.Contains(req.Body, `"out_refund_no":"RF001"`), true)
		gt.Assert(strings.Contains(req.Body, `"refund":100`), true)
		gt.Assert(strings.Contains(req.Authorization, "WECHATPAY2-SHA256-RSA2048"), true)
	})
}

func TestBuildAlipayGatewayRequest(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		privateKey := mustTestRSAPrivateKey(t)
		cfg := paymentProviderConfig{
			AppId:      "2021000000000001",
			GatewayUrl: "https://openapi.alipay.com/gateway.do",
			PrivateKey: encodeTestPrivateKeyPEM(t, privateKey),
		}

		requestUrl, form, err := buildAlipayGatewayRequest(
			cfg,
			"alipay.trade.query",
			`{"out_trade_no":"ORD001"}`,
			time.Date(2026, 5, 17, 10, 0, 0, 0, time.UTC),
		)
		gt.AssertNil(err)
		gt.Assert(requestUrl, "https://openapi.alipay.com/gateway.do")
		gt.Assert(form.Get("app_id"), "2021000000000001")
		gt.Assert(form.Get("method"), "alipay.trade.query")
		gt.Assert(form.Get("sign_type"), "RSA2")
		gt.Assert(form.Get("charset"), "UTF-8")
		gt.Assert(form.Get("timestamp"), "2026-05-17 10:00:00")
		gt.AssertNE(form.Get("sign"), "")
	})
}

func TestAlipayCanonicalStringExcludesSign(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		values := url.Values{}
		values.Set("method", "alipay.trade.query")
		values.Set("sign", "SHOULD_NOT_BE_INCLUDED")
		values.Set("app_id", "app")

		gt.Assert(alipayCanonicalString(values), "app_id=app&method=alipay.trade.query")
	})
}

func TestAlipayNotifyCanonicalStringExcludesSignAndSignType(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		values := map[string]string{
			"app_id":       "app",
			"out_trade_no": "ORD001",
			"sign":         "SHOULD_NOT_BE_INCLUDED",
			"sign_type":    "RSA2",
			"trade_status": "TRADE_SUCCESS",
		}

		gt.Assert(alipayNotifyCanonicalString(values), "app_id=app&out_trade_no=ORD001&trade_status=TRADE_SUCCESS")
	})
}

func TestDecryptWechatPayResource(t *testing.T) {
	gtest.C(t, func(gt *gtest.T) {
		key := "12345678901234567890123456789012"
		plaintext := []byte(`{"out_trade_no":"ORD001"}`)
		block, err := aes.NewCipher([]byte(key))
		gt.AssertNil(err)
		aesGCM, err := cipher.NewGCM(block)
		gt.AssertNil(err)
		nonce := "notify-nonce"
		associatedData := "transaction"
		ciphertext := aesGCM.Seal(nil, []byte(nonce), plaintext, []byte(associatedData))

		decrypted, err := decryptWechatPayResource(key, base64.StdEncoding.EncodeToString(ciphertext), nonce, associatedData)
		gt.AssertNil(err)
		gt.Assert(string(decrypted), string(plaintext))
	})
}

func mustTestRSAPrivateKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key failed: %v", err)
	}
	return key
}

func encodeTestPrivateKeyPEM(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key failed: %v", err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw}))
}
