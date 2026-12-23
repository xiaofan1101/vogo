package apisweep

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

// 支付回调的用例。三种回调的验签材料都由平台在后台配置：通用 HMAC 支付的回调密钥、支付宝公钥、微信支付平台公钥和
// APIv3 密钥。巡检按真实流程配上自己生成的密钥，替渠道签名发回调；每次回调付清平台刚给测试租户建的一笔订单。

func init() {
	registerCases(map[string]caseFunc{
		"POST /payment/callback":            caseGenericPaymentCallback,
		"POST /payment/alipay/callback":     caseAlipayPaymentCallback,
		"POST /payment/wechat-pay/callback": caseWechatPayCallback,
	})
}

const (
	portalHMACSecret   = "apisweep-generic-hmac-callback-secret"
	portalPayAlipayApp = "2021000000000002"
	// portalWechatAPIv3Key 是微信支付 APIv3 密钥：通知正文用它做 AES-256-GCM 加密，长度必须是 32 字节。
	portalWechatAPIv3Key = "apisweep0apisweep0apisweep012345"
	portalWechatMchID    = "1900000001"
	// portalWechatNonceLen 是 AES-GCM 的随机数长度（12 字节）。
	portalWechatNonceLen = 12
	portalOrderMonths    = 1
	centsPerYuan         = 100
)

// portalOrder 是平台给测试租户新建的一笔待支付订单。
type portalOrder struct {
	id     string
	no     string
	amount int64
}

// newPortalOrder 由平台给测试租户按租户当前套餐建一笔续费订单（每个回调付清一笔新订单，不动测试数据里的订单）。
func newPortalOrder(c *caseCtx) portalOrder {
	packageID := c.value("SELECT package_id FROM public.tenant WHERE id = $1", testTenant)
	res := c.call("POST /admin/platform/commerce/order/create", c.env().platform, request{body: map[string]any{
		"tenantId": testTenant, "packageId": packageID, "months": portalOrderMonths, "subject": "接口巡检-支付回调"}})
	data := dataMap(res.Data)
	amount, _ := strconv.ParseInt(dataString(data, "amountCents"), 10, 64)
	return portalOrder{id: dataString(data, "id"), no: dataString(data, "orderNo"), amount: amount}
}

// savePaymentConfig 由平台保存支付渠道配置并启用；启用要求配齐该渠道的全部密钥。
func savePaymentConfig(c *caseCtx, config map[string]any) {
	config["enabled"] = true
	c.call("POST /admin/platform/commerce/payment/config/update", c.env().platform, request{body: config})
}

// caseGenericPaymentCallback 通用 HMAC 支付：签名是回调密钥对约定原文做 HMAC-SHA256（十六进制）。
func caseGenericPaymentCallback(c *caseCtx, req *request) {
	savePaymentConfig(c, map[string]any{"code": "generic_hmac", "name": "接口巡检-通用 HMAC 支付", "callbackSecret": portalHMACSecret})
	order := newPortalOrder(c)
	body := map[string]any{"provider": "generic_hmac", "orderId": order.id, "providerTradeNo": newPortalUsername("trade"),
		"amountCents": order.amount, "timestamp": time.Now().UTC().Format(time.RFC3339), "nonce": newPortalUsername("nonce")}
	canonical := fmt.Sprintf("amountCents=%d&nonce=%s&orderId=%s&provider=%s&providerTradeNo=%s&timestamp=%s",
		order.amount, body["nonce"], order.id, body["provider"], body["providerTradeNo"], body["timestamp"])
	mac := hmac.New(sha256.New, []byte(portalHMACSecret))
	mac.Write([]byte(canonical))
	body["signature"] = hex.EncodeToString(mac.Sum(nil))
	req.body = body
	req.as = &c.env().tenantAn
}

// caseAlipayPaymentCallback 支付宝异步通知：平台配的“支付宝公钥”是巡检生成的公钥，通知用对应私钥按 RSA2 签名。
func caseAlipayPaymentCallback(c *caseCtx, req *request) {
	key := newRSAKey()
	savePaymentConfig(c, map[string]any{"code": "alipay", "name": "接口巡检-支付宝", "appId": portalPayAlipayApp,
		"privateKey": privatePEM(key), "alipayPublicKey": publicPEM(key)})
	order := newPortalOrder(c)
	form := map[string]any{"app_id": portalPayAlipayApp, "out_trade_no": order.no, "trade_no": newPortalUsername("alipay_trade"),
		"total_amount": fmt.Sprintf("%d.%02d", order.amount/centsPerYuan, order.amount%centsPerYuan), "trade_status": "TRADE_SUCCESS",
		"notify_id": newPortalUsername("alipay_notify"), "notify_time": time.Now().Format(time.DateTime), "charset": "utf-8",
		"version": "1.0", "sign_type": "RSA2"}
	form["sign"] = signRSA2(key, alipaySignContent(form))
	req.body = form
	req.as = &c.env().tenantAn
}

// caseWechatPayCallback 微信支付 v3 通知：交易结果用 APIv3 密钥加密放进 resource，整段正文连同时间戳、随机串用平台私钥签名，
// 签名放在 Wechatpay-* 请求头里。平台配的“微信支付平台公钥”是巡检生成的公钥。
func caseWechatPayCallback(c *caseCtx, req *request) {
	key := newRSAKey()
	savePaymentConfig(c, map[string]any{"code": "wechat_pay", "name": "接口巡检-微信支付", "mchId": portalWechatMchID,
		"merchantSerialNo": "apisweep", "merchantPrivateKey": privatePEM(key), "apiV3Key": portalWechatAPIv3Key, "platformPublicKey": publicPEM(key)})
	order := newPortalOrder(c)
	trade, err := json.Marshal(map[string]any{"out_trade_no": order.no, "transaction_id": newPortalUsername("wechat_trade"),
		"trade_state": "SUCCESS", "amount": map[string]any{"total": order.amount}})
	if err != nil {
		panic(err)
	}
	nonce := newPortalUsername("n")[:portalWechatNonceLen]
	req.body = map[string]any{"id": newPortalUsername("wechat_notify"), "event_type": "TRANSACTION.SUCCESS",
		"resource": map[string]any{"algorithm": "AEAD_AES_256_GCM", "ciphertext": sealWechatResource(trade, nonce, "transaction"),
			"nonce": nonce, "associated_data": "transaction"}}
	req.header = wechatPaySignedHeaders(key, req.body)
	req.as = &c.env().tenantAn
}

// sealWechatResource 按微信支付的方式加密通知正文：AES-256-GCM，密钥是 APIv3 密钥，结果 base64。
func sealWechatResource(plain []byte, nonce, associated string) string {
	block, err := aes.NewCipher([]byte(portalWechatAPIv3Key))
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(aead.Seal(nil, []byte(nonce), plain, []byte(associated)))
}

// wechatPaySignedHeaders 对“时间戳\n随机串\n正文\n”签名。正文按巡检客户端发出时同样的 JSON 编码，签名原文与实际发出的一致。
func wechatPaySignedHeaders(key *rsa.PrivateKey, body map[string]any) map[string]string {
	raw, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := newPortalUsername("wechat_nonce")
	return map[string]string{"Wechatpay-Timestamp": timestamp, "Wechatpay-Nonce": nonce, "Wechatpay-Serial": "apisweep",
		"Wechatpay-Signature": signRSA2(key, timestamp+"\n"+nonce+"\n"+string(raw)+"\n")}
}
