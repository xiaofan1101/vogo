package commerce

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 修复前支付渠道的网关、接口地址只限长度：持有支付配置权限的人能把带签名和 app_auth_token 的请求发往任意主机
// （包括内网和 http 明文）。现在只允许官方域名（含沙箱）的 https 地址。
func TestPaymentGatewayAddressesAreLimitedToOfficialHosts(t *testing.T) {
	key := encodeTestPrivateKeyPEM(t, mustTestRSAPrivateKey(t))
	alipay := func(address string) error {
		_, _, err := buildAlipayGatewayRequest(paymentProviderConfig{AppId: "app", PrivateKey: key, GatewayUrl: address}, "alipay.trade.query", "{}", time.Now())
		return err
	}
	wechat := func(address string) error {
		_, err := buildWechatPayQueryRequest(paymentProviderConfig{BaseUrl: address, MchId: "1", MerchantSerialNo: "SERIAL", MerchantPrivateKey: key}, "order", "nonce", "1")
		return err
	}
	if err := alipay(""); err != nil {
		t.Fatalf("the default alipay gateway must be accepted: %v", err)
	}
	if err := wechat(""); err != nil {
		t.Fatalf("the default wechat pay base must be accepted: %v", err)
	}
	for _, address := range []string{"https://evil.example.com/gateway.do", "http://openapi.alipay.com/gateway.do", "https://10.0.0.1/gateway.do", "https://openapi.alipay.com.evil.example.com/gateway.do"} {
		if alipay(address) == nil {
			t.Fatalf("alipay gateway %q must be rejected", address)
		}
	}
	for _, address := range []string{"https://evil.example.com", "http://api.mch.weixin.qq.com"} {
		if wechat(address) == nil {
			t.Fatalf("wechat pay base %q must be rejected", address)
		}
	}
	for _, address := range []string{"https://openapi.alipay.com/gateway.do", "https://openapi-sandbox.dl.alipaydev.com/gateway.do"} {
		if err := validatePaymentProviderURL("alipay", address); err != nil {
			t.Fatalf("official alipay gateway %q must be accepted: %v", address, err)
		}
	}
	for _, address := range []string{"https://api.mch.weixin.qq.com", "https://api2.mch.weixin.qq.com"} {
		if err := validatePaymentProviderURL("wechat_pay", address); err != nil {
			t.Fatalf("official wechat pay base %q must be accepted: %v", address, err)
		}
	}
}

// 修复前支付出站请求用裸 http.Client：不拦内网地址，也跟随重定向。现在走出站安全策略。
func TestPaymentProviderRequestsRefusePrivateAddresses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) }))
	defer server.Close()
	if _, err := doPaymentProviderHTTPRequest(context.Background(), paymentProviderHTTPRequest{Method: http.MethodGet, Url: server.URL}); err == nil {
		t.Fatal("a payment request to a loopback address must be refused")
	}
}

// 修复前支付宝、微信的网关响应在公钥未配置时直接放行：退款结果、查单结果不经验签就被采信。
func TestPaymentResponsesRequireTheChannelPublicKey(t *testing.T) {
	if err := verifyAlipayGatewayResponse(paymentProviderConfig{}, []byte(`{"alipay_trade_refund_response":{"code":"10000"},"sign":"x"}`), "alipay_trade_refund_response"); err == nil {
		t.Fatal("an alipay response must not be trusted without the alipay public key")
	}
	if err := verifyWechatPayResponse(paymentProviderConfig{}, paymentProviderHTTPResponse{Body: []byte(`{}`), Header: http.Header{}}); err == nil {
		t.Fatal("a wechat pay response must not be trusted without the platform public key")
	}
}

// 支付宝旧沙箱域名仍在使用中的环境也要能配置。
func TestPaymentGatewayAcceptsTheLegacyAlipaySandbox(t *testing.T) {
	if err := validatePaymentProviderURL("alipay", "https://openapi.alipaydev.com/gateway.do"); err != nil {
		t.Fatalf("the legacy alipay sandbox must be accepted: %v", err)
	}
}
