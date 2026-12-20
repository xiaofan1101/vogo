package apisweep

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net/url"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"vogo/internal/consts"
)

func init() {
	registerCases(map[string]caseFunc{
		"POST /member/oauth/complete":                      caseCompleteOAuth,
		"POST /member/oauth/register/confirm":              caseRegisterOAuth,
		"POST /member/identities/bind/confirm":             caseBindExternal,
		"POST /member/identities/unbind":                   caseUnbindExternal,
		"POST /member/qr/approve":                          casePhoneApproval,
		"POST /member/qr/complete":                         caseComputerComplete,
		"POST /member/qr/register/confirm":                 caseComputerRegister,
		"POST /member/password/set":                        caseSetLocalPassword,
		"POST /member/oauth/events/apple/{appRef}/{scope}": caseAppleEvent,
	})
}

func consent(c *caseCtx) map[string]any {
	v := c.mustCall("GET /site/legal/versions", c.env().tenantAn, request{})
	return map[string]any{"confirm": true, "termsVersion": v["termsVersion"], "privacyVersion": v["privacyVersion"]}
}

func ticketFrom(c *caseCtx, raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Query().Get("ticket") == "" {
		c.s.t.Fatalf("%s 没有拿到授权票据", c.op.key())
	}
	return u.Query().Get("ticket")
}

// 浏览器先进入授权页，再持绑定 Cookie 提交授权码。模拟网关按 code 区分用户，重复认证沿用同一用户。
func exchangeTicket(c *caseCtx, start map[string]any, subject string) (string, string) {
	entry := ticketFrom(c, dataString(start, "entryUrl"))
	browser, _ := newVerifier()
	headers := browserCookie(browser)
	c.mustCall("GET /member/oauth/entry", c.env().tenantAn, request{query: map[string]any{"ticket": entry}, header: headers})
	result := c.mustCall("POST /member/oauth/jsapi/code", c.env().tenantAn, request{body: map[string]any{"entry": entry, "code": subject}, header: headers})
	return ticketFrom(c, dataString(result, "url")), browser
}

func oauthProof(c *caseCtx, who identity, subject, purpose, action string) request {
	verifier, challenge := newVerifier()
	start := c.mustCall("POST /member/oauth/start", who, request{body: map[string]any{
		"providerId": alipayProvider(c).providerID, "scene": "in_app", "purpose": purpose, "action": action, "challenge": challenge}})
	ticket, _ := exchangeTicket(c, start, subject)
	return request{as: &who, body: map[string]any{"ticket": ticket, "verifier": verifier}}
}

func caseCompleteOAuth(c *caseCtx, req *request) {
	*req = oauthProof(c, c.env().tenantAn, newPortalUsername("social"), "login", "")
}

func registerOAuth(c *caseCtx, subject string) request {
	first := oauthProof(c, c.env().tenantAn, subject, "login", "")
	result := c.mustCall("POST /member/oauth/complete", c.env().tenantAn, first)
	body := consent(c)
	body["ticket"], body["verifier"] = result["grant"], first.body["verifier"]
	return request{as: &c.env().tenantAn, body: body}
}

func caseRegisterOAuth(c *caseCtx, req *request) {
	*req = registerOAuth(c, newPortalUsername("external"))
}

// 无密码账号用自己的第三方身份重新验证，使用独立会话，不复用已退出的巡检会员。
func caseSetLocalPassword(c *caseCtx, req *request) {
	subject := newPortalUsername("passwordless")
	user := c.mustCall("POST /member/oauth/register/confirm", c.env().tenantAn, registerOAuth(c, subject))
	who := identity{name: "无密码会员", host: testTenantHost, token: dataString(user, "accessToken")}
	result := c.mustCall("POST /member/oauth/complete", who, oauthProof(c, who, subject, "reauth", "set_password"))
	req.as = &who
	req.body = map[string]any{"grant": result["grant"], "password": portalNewPassword}
}

func bindExternal(c *caseCtx, m portalMember) request {
	proof := oauthProof(c, m.who, newPortalUsername("bind"), "bind", "")
	result := c.mustCall("POST /member/oauth/complete", m.who, proof)
	return request{as: &m.who, body: map[string]any{"grant": reauthGrant(c, m, "bind"), "newGrant": result["grant"], "verifier": proof.body["verifier"]}}
}

func caseBindExternal(c *caseCtx, req *request) {
	*req = bindExternal(c, newPortalMember(c, "socialbind"))
}

func caseUnbindExternal(c *caseCtx, req *request) {
	m := newPortalMember(c, "socialunbind")
	c.mustCall("POST /member/identities/bind/confirm", m.who, bindExternal(c, m))
	m = loginPortalMember(c, m.username)
	security := c.mustCall("GET /member/security", m.who, request{})
	req.as = &m.who
	req.body = map[string]any{"grant": reauthGrant(c, m, "unbind"), "identityId": firstItem(security, "identities")["id"]}
}

// 手机与电脑各持独立凭据。拒绝未明确确认的请求后，同一张票据仍可用于真正批准。
func phoneApproval(c *caseCtx, qr portalQR) request {
	verifier, challenge := newVerifier()
	start := c.mustCall("POST /member/qr/mobile/start", c.env().tenantAn, request{body: map[string]any{"ticket": qr.ticket, "challenge": challenge}})
	ticket, browser := exchangeTicket(c, start, newPortalUsername("qr"))
	return request{as: &c.env().tenantAn, body: map[string]any{"ticket": ticket, "verifier": verifier, "confirm": true}, header: browserCookie(browser)}
}

func casePhoneApproval(c *caseCtx, req *request) {
	*req = phoneApproval(c, startQR(c))
	c.call(c.op.key(), *req.as, request{body: map[string]any{"ticket": req.body["ticket"], "verifier": req.body["verifier"]}, header: req.header,
		wantError: &failureExpectation{Status: 400, Code: consts.CodeParamInvalid, Reason: "member_auth.qr_confirmation_required"}})
}

func caseComputerComplete(c *caseCtx, req *request) {
	qr := startQR(c)
	c.mustCall("POST /member/qr/approve", c.env().tenantAn, phoneApproval(c, qr))
	req.as = &c.env().tenantAn
	req.body = map[string]any{"id": qr.id, "verifier": qr.verifier}
}

func caseComputerRegister(c *caseCtx, req *request) {
	var first request
	caseComputerComplete(c, &first)
	result := c.mustCall("POST /member/qr/complete", *first.as, first)
	req.as = first.as
	req.body = consent(c)
	req.body["id"], req.body["verifier"], req.body["ticket"] = first.body["id"], first.body["verifier"], result["grant"]
}

// 应用凭据与通知签名使用不同的临时密钥。公钥经本轮模拟的 Apple JWKS 接口提供。
func caseAppleEvent(c *caseCtx, req *request) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		c.s.t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		c.s.t.Fatal(err)
	}
	const app = "example.apisweep.apple"
	row := c.mustCall("POST /admin/member/oauth/providers/create", c.env().tenant, request{body: map[string]any{
		"name": "巡检 Apple 通知", "provider": "apple", "mode": "custom", "clientId": app + ".web", "primaryAppId": app, "keyId": "SWEEPKEY01", "teamId": "SWEEPTEAM1", "status": 1,
		"privateKey": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))}})
	now := time.Now().Unix()
	event := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": "https://appleid.apple.com", "aud": app, "iat": now, "jti": newPortalUsername("apple"),
		"events": map[string]any{"type": "consent-revoked", "event_time": now, "sub": newPortalUsername("apple_sub")}})
	event.Header["kid"] = "sweep"
	signed, err := event.SignedString(c.env().providers.apple)
	if err != nil {
		c.s.t.Fatal(err)
	}
	req.as = &c.env().tenantAn
	req.query = map[string]any{"appRef": row["id"], "scope": testTenant}
	req.body = map[string]any{"payload": signed}
}
