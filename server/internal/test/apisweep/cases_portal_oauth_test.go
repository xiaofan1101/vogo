package apisweep

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"vogo/internal/library/memberoauth"
)

// 第三方登录和扫码登录的用例。巡检给测试租户配一个自建的支付宝登录方式（支付宝同时支持网页、App 内和电脑扫码），
// 密钥对在巡检里生成：发起授权、创建扫码会话不连外部；支付宝的授权取消通知用同一把私钥签名，能真的通过验签。
// 由本地 HTTPS 测试服务模拟换取身份和公钥，不向实际服务商发请求。

func init() {
	registerCases(map[string]caseFunc{
		"POST /member/oauth/start":                          caseOAuthStart,
		"POST /member/qr/start":                             caseQRStart,
		"GET /member/qr/status":                             caseQRStatus,
		"POST /member/qr/cancel":                            caseQRCancel,
		"POST /member/qr/mobile/start":                      caseQRMobileStart,
		"POST /member/oauth/events/alipay/{appRef}/{scope}": caseAlipayEvent,
		"GET /member/oauth/entry":                           caseOAuthEntry,
		"GET /member/oauth/callback/{provider}/{appRef}":    caseAlipayJSAPICallback,
		"POST /member/oauth/jsapi/code":                     caseAlipayJSAPICode,
		"GET /member/qr/scan":                               caseQRScan,
	})
}

const (
	// portalRSABits 是巡检生成的 RSA 密钥长度：支付宝配置要求至少 2048 位。
	portalRSABits = 2048
	// portalAlipayAppID 是巡检配置的支付宝应用编号（自建配置，只在一次性测试库里）。
	portalAlipayAppID = "2021000000000001"
	// portalQRProofHeader 是电脑轮询、取消扫码时证明自己是发起方的请求头，值是创建时 pollChallenge 对应的原文。
	portalQRProofHeader = "X-Member-QR-Proof"
	// portalBrowserCookie 是中央登录域绑定浏览器的 Cookie：入口页写入，回调和 H5 授权码交换时核对。
	portalBrowserCookie = "__Host-vogo-member-browser"
	// portalJSAPICode 是填给支付宝 H5 授权码交换的授权码。
	portalJSAPICode = "sweep-auth-code"
)

// portalAlipay 是巡检配的支付宝登录方式和它的密钥。
type portalAlipay struct {
	providerID string
	key        *rsa.PrivateKey
}

var portalAlipays perSweep[portalAlipay]

func alipayProvider(c *caseCtx) *portalAlipay {
	return portalAlipays.get(c, func() *portalAlipay { return saveAlipayProvider(c) })
}

// saveAlipayProvider 在测试租户后台保存自建的支付宝登录方式：应用私钥和“支付宝公钥”都用巡检生成的同一对密钥，
// 巡检因此能替支付宝给通知签名。
func saveAlipayProvider(c *caseCtx) *portalAlipay {
	key := c.env().providers.alipay
	res := c.call("POST /admin/member/oauth/providers/create", c.env().tenant, request{body: map[string]any{
		"provider": "alipay", "mode": "custom", "name": "接口巡检-支付宝", "clientId": portalAlipayAppID,
		"privateKey": privatePEM(key), "publicKey": publicPEM(key), "subjectType": "open_id", "status": 1, "allowRegistration": true}})
	return &portalAlipay{providerID: dataString(dataMap(res.Data), "id"), key: key}
}

func newRSAKey() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, portalRSABits)
	if err != nil {
		panic(err)
	}
	return key
}

func privatePEM(key *rsa.PrivateKey) string {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		panic(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func publicPEM(key *rsa.PrivateKey) string {
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		panic(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// signRSA2 是支付宝的 RSA2 签名：对原文做 SHA256withRSA，再 base64。
func signRSA2(key *rsa.PrivateKey, content string) string {
	digest := sha256.Sum256([]byte(content))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(signature)
}

// alipaySignContent 是支付宝通知的验签原文：去掉 sign、sign_type 和空值，按参数名排序后用 & 连接 key=value。
func alipaySignContent(values map[string]any) string {
	keys := make([]string, 0, len(values))
	for k := range values {
		if k != "sign" && k != "sign_type" && dataString(values, k) != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+dataString(values, k))
	}
	return strings.Join(parts, "&")
}

// caseOAuthStart 发起网页登录授权：challenge 是浏览器自己保管的随机凭证的摘要，完成授权时要拿凭证原文核对。
func caseOAuthStart(c *caseCtx, req *request) {
	_, challenge := newVerifier()
	req.body = map[string]any{"providerId": alipayProvider(c).providerID, "purpose": "login", "scene": "web", "challenge": challenge}
	req.as = &c.env().tenantAn
}

// portalQR 是一次电脑扫码会话：poll 是电脑轮询用的证明原文，ticket 是二维码里给手机扫的票据。
type portalQR struct {
	verifier string
	id       string
	poll     string
	ticket   string
}

func qrStartBody(c *caseCtx, poll, completion string) map[string]any {
	return map[string]any{"providerId": alipayProvider(c).providerID, "pollChallenge": memberoauth.Hash(poll),
		"completionChallenge": completion, "deviceHint": "接口巡检电脑"}
}

// startQR 创建一个扫码会话，返回编号、轮询证明和扫码票据。
func startQR(c *caseCtx) portalQR {
	poll, _ := newVerifier()
	verifier, challenge := newVerifier()
	body := qrStartBody(c, poll, challenge)
	data := c.mustCall("POST /member/qr/start", c.env().tenantAn, request{body: body})
	ticket := ""
	if u, err := url.Parse(dataString(data, "scanUrl")); err == nil {
		ticket = u.Query().Get("ticket")
	}
	return portalQR{verifier: verifier, id: dataString(data, "id"), poll: poll, ticket: ticket}
}

func caseQRStart(c *caseCtx, req *request) {
	poll, _ := newVerifier()
	_, challenge := newVerifier()
	req.body = qrStartBody(c, poll, challenge)
	req.as = &c.env().tenantAn
}

// caseQRStatus 查自己刚创建的扫码会话，请求头带上轮询证明。
func caseQRStatus(c *caseCtx, req *request) {
	qr := startQR(c)
	req.query = map[string]any{"id": qr.id}
	req.header = map[string]string{portalQRProofHeader: qr.poll}
	req.as = &c.env().tenantAn
}

// caseQRCancel 取消自己刚创建的扫码会话。
func caseQRCancel(c *caseCtx, req *request) {
	qr := startQR(c)
	req.body = map[string]any{"id": qr.id}
	req.header = map[string]string{portalQRProofHeader: qr.poll}
	req.as = &c.env().tenantAn
}

// caseQRMobileStart 手机扫码后用二维码里的票据发起 App 内授权（支付宝支持 App 内场景）。
func caseQRMobileStart(c *caseCtx, req *request) {
	qr := startQR(c)
	_, challenge := newVerifier()
	req.body = map[string]any{"ticket": qr.ticket, "challenge": challenge}
	req.as = &c.env().tenantAn
}

// caseAlipayEvent 替支付宝发一条“用户取消授权”通知：按支付宝通知的格式填参数，用配置里的那对密钥签名；
// scope 是租户编号（租户自建配置的通知地址），appRef 是登录方式编号。
func caseAlipayEvent(c *caseCtx, req *request) {
	provider := alipayProvider(c)
	content, err := json.Marshal(map[string]string{"app_id": portalAlipayAppID, "open_id": "sweep-open-id",
		"cancel_time": strconv.FormatInt(time.Now().UnixMilli(), 10)})
	if err != nil {
		panic(err)
	}
	form := map[string]any{"app_id": portalAlipayAppID, "msg_method": "alipay.open.auth.userauth.cancelled",
		"biz_content": string(content), "notify_id": newPortalUsername("notify"), "charset": "utf-8", "version": "1.1",
		"utc_timestamp": strconv.FormatInt(time.Now().UnixMilli(), 10), "sign_type": "RSA2"}
	form["sign"] = signRSA2(provider.key, alipaySignContent(form))
	req.query = map[string]any{"appRef": provider.providerID, "scope": testTenant}
	req.body = form
	req.as = &c.env().tenantAn
}

// startOAuth 发起一次支付宝授权，返回中央登录域入口的票据。
func startOAuth(c *caseCtx, scene string) string {
	_, challenge := newVerifier()
	res := c.call("POST /member/oauth/start", c.env().tenantAn, request{body: map[string]any{"providerId": alipayProvider(c).providerID,
		"purpose": "login", "scene": scene, "challenge": challenge}})
	if u, err := url.Parse(dataString(dataMap(res.Data), "entryUrl")); err == nil {
		return u.Query().Get("ticket")
	}
	return ""
}

// browserCookie 是浏览器带着的绑定 Cookie：入口页收到合法的值就沿用它，巡检因此知道后面要带的值。
func browserCookie(browser string) map[string]string {
	return map[string]string{"Cookie": portalBrowserCookie + "=" + browser}
}

// enterInApp 发起支付宝 App 内授权并打开入口页，流程进入“已开始”，返回入口票据和浏览器绑定值。
func enterInApp(c *caseCtx) (string, string) {
	ticket := startOAuth(c, "in_app")
	browser, _ := newVerifier()
	c.call("GET /member/oauth/entry", c.env().tenantAn, request{query: map[string]any{"ticket": ticket}, header: browserCookie(browser)})
	return ticket, browser
}

// caseOAuthEntry 打开刚发起的网页授权的入口页：核对票据、绑定浏览器后跳到支付宝授权页（303）。
func caseOAuthEntry(c *caseCtx, req *request) {
	browser, _ := newVerifier()
	req.query = map[string]any{"ticket": startOAuth(c, "web")}
	req.header = browserCookie(browser)
	req.as = &c.env().tenantAn
}

// caseAlipayJSAPICallback 支付宝 App 内授权进入回调地址时带 entry：同一浏览器打开时渲染调起支付宝 H5 授权的页面。
func caseAlipayJSAPICallback(c *caseCtx, req *request) {
	ticket, browser := enterInApp(c)
	req.query = map[string]any{"provider": "alipay", "appRef": alipayProvider(c).providerID, "entry": ticket}
	req.header = browserCookie(browser)
	req.as = &c.env().tenantAn
}

// caseAlipayJSAPICode 用真实的入口票据和浏览器绑定提交 H5 授权码，向模拟网关换取身份。
func caseAlipayJSAPICode(c *caseCtx, req *request) {
	ticket, browser := enterInApp(c)
	req.body = map[string]any{"entry": ticket, "code": portalJSAPICode}
	req.header = browserCookie(browser)
	req.as = &c.env().tenantAn
}

// caseQRScan 手机扫码打开二维码里的地址：用刚创建的扫码会话的票据，渲染确认页。
func caseQRScan(c *caseCtx, req *request) {
	req.query = map[string]any{"ticket": startQR(c).ticket}
	req.as = &c.env().tenantAn
}
