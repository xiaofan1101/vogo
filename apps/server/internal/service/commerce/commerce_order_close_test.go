package commerce

import (
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"strings"
	"testing"
)

// wechatCloseTestChannel 是一个签名完整的微信支付测试渠道：关单请求返回 close 的状态码，查单返回 queryStatus 和 queryBody。
// 返回渠道配置和按顺序记录的请求（方法 + 路径）。
func wechatCloseTestChannel(t *testing.T, closeStatus, queryStatus int, queryBody string) (paymentProviderConfig, *[]string) {
	t.Helper()
	return wechatCloseTestChannelWithQueryHook(t, closeStatus, queryStatus, queryBody, nil)
}

// wechatCloseTestChannelWithQueryHook 与 wechatCloseTestChannel 相同，另在返回查单结果之前调用 beforeQuery（不为空时），
// 用来模拟关单和查单之间到达的付款回调。
func wechatCloseTestChannelWithQueryHook(t *testing.T, closeStatus, queryStatus int, queryBody string, beforeQuery func()) (paymentProviderConfig, *[]string) {
	t.Helper()
	key := mustTestRSAPrivateKey(t)
	privateKey := encodeTestPrivateKeyPEM(t, key)
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	cfg := paymentProviderConfig{Code: "wechat_pay", Enabled: true, MchId: "merchant", MerchantSerialNo: "serial", MerchantPrivateKey: privateKey,
		PlatformPublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicKey}))}
	signature, err := signSHA256WithRSA(privateKey, "1779012000\nnonce\n"+queryBody+"\n")
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	original := paymentProviderHTTPClient
	paymentProviderHTTPClient = &http.Client{Transport: refundTestTransport(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if strings.HasSuffix(r.URL.Path, "/close") {
			return &http.Response{StatusCode: closeStatus, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		}
		if beforeQuery != nil {
			beforeQuery()
		}
		return &http.Response{StatusCode: queryStatus, Body: io.NopCloser(strings.NewReader(queryBody)),
			Header: http.Header{"Wechatpay-Timestamp": {"1779012000"}, "Wechatpay-Nonce": {"nonce"}, "Wechatpay-Signature": {signature}}}, nil
	})}
	t.Cleanup(func() { paymentProviderHTTPClient = original })
	return cfg, &calls
}

// 关闭订单先请求渠道关单，再用验签的查单结果确认渠道交易的最终状态：关单之后客户就付不了钱，查单结果决定本地怎么处理。
func TestChannelTradeIsClosedBeforeItsStateIsConfirmed(t *testing.T) {
	cfg, calls := wechatCloseTestChannel(t, http.StatusNoContent, http.StatusOK, `{"out_trade_no":"order-1","trade_state":"CLOSED","amount":{"total":500}}`)
	trade, err := closeAndConfirmRemoteTrade(t.Context(), cfg, "order-1")
	if err != nil {
		t.Fatal(err)
	}
	if trade.State != remoteTradeClosed {
		t.Fatalf("a closed channel trade must be reported as closed, got %+v", trade)
	}
	if len(*calls) != 2 || !strings.HasSuffix((*calls)[0], "/close") || !strings.HasPrefix((*calls)[1], http.MethodGet) {
		t.Fatalf("the trade must be closed before it is queried, got %v", *calls)
	}
}

func TestChannelTradeStatesAreMapped(t *testing.T) {
	for name, test := range map[string]struct {
		closeStatus, queryStatus int
		body                     string
		want                     remoteTradeState
		fails                    bool
	}{
		"never created": {closeStatus: http.StatusNotFound, queryStatus: http.StatusNotFound, body: `{"code":"ORDER_NOT_EXIST","message":"订单不存在"}`, want: remoteTradeNotFound},
		"paid":          {closeStatus: http.StatusBadRequest, queryStatus: http.StatusOK, body: `{"out_trade_no":"order-1","transaction_id":"wx-1","trade_state":"SUCCESS","amount":{"total":500}}`, want: remoteTradePaid},
		"still open":    {closeStatus: http.StatusNoContent, queryStatus: http.StatusOK, body: `{"out_trade_no":"order-1","trade_state":"NOTPAY","amount":{"total":500}}`, want: remoteTradeOpen},
		"refunded":      {closeStatus: http.StatusBadRequest, queryStatus: http.StatusOK, body: `{"out_trade_no":"order-1","trade_state":"REFUND","amount":{"total":500}}`, fails: true},
		"server error":  {closeStatus: http.StatusInternalServerError, queryStatus: http.StatusOK, body: `{}`, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, _ := wechatCloseTestChannel(t, test.closeStatus, test.queryStatus, test.body)
			trade, err := closeAndConfirmRemoteTrade(t.Context(), cfg, "order-1")
			if test.fails {
				if err == nil {
					t.Fatalf("%s must not be treated as closed or paid, got %+v", name, trade)
				}
				return
			}
			if err != nil || trade.State != test.want {
				t.Fatalf("state = %+v %v, want %v", trade, err, test.want)
			}
		})
	}
}

// 没有商户凭据的渠道不可能有这笔交易，跳过；启用了但凭据不全的渠道无法确认状态，拒绝关单。
func TestOnlyChannelsWithMerchantCredentialsAreClosed(t *testing.T) {
	if paymentProviderMayHoldTrade(paymentProviderConfig{Code: "alipay"}) {
		t.Fatal("a disabled channel without merchant credentials cannot hold the trade")
	}
	if !paymentProviderMayHoldTrade(paymentProviderConfig{Code: "alipay", Enabled: true}) {
		t.Fatal("an enabled channel must be checked even when its configuration is incomplete")
	}
	if !paymentProviderMayHoldTrade(paymentProviderConfig{Code: "wechat_pay", MchId: "merchant"}) {
		t.Fatal("a disabled channel that still has merchant credentials may hold an old trade")
	}
}
