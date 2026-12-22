package apisweep

import (
	"fmt"
	"sync/atomic"

	"vogo/internal/library/captcha"
	"vogo/internal/service/passwordreset"
	systemconfig "vogo/internal/service/system/config"
)

// 用当前流程收到的验证码完成手机号、邮箱和找回密码的验证。
func init() {
	registerCases(map[string]caseFunc{
		"POST /member/sms/send":              caseSMSSend,
		"POST /member/password/forgot/send":  caseForgotSend,
		"POST /member/email/code":            caseEmailCode,
		"POST /member/sms/verify":            caseSMSVerify,
		"POST /member/sms/register/confirm":  caseSMSRegister,
		"POST /member/phone/bind":            casePhoneBind,
		"POST /member/phone/change":          casePhoneChange,
		"POST /member/phone/unbind":          casePhoneUnbind,
		"POST /member/email/change":          caseEmailChange,
		"POST /member/password/forgot/reset": caseForgotReset,
	})
}

const (
	// portalSMSEndpoint 是短信渠道的通用 HTTP 网关地址：保存时要求 https 公网地址，巡检在本地接收请求。
	portalSMSEndpoint = "https://sms-gateway.apisweep.example/send"
	portalSMSToken    = "apisweep-sms-gateway-token"
	// portalSMSTemplate 是会员验证码短信模板：会员短信登录要求模板里只有 {{code}} 一个变量。
	portalSMSTemplate = "【接口巡检】验证码 {{code}}，5 分钟内有效。"
	portalSMSPrefix   = "+86"
	// 短信登录配置的额度和时限取后台允许范围内的常用值。
	portalSMSHourLimit      = 5
	portalSMSDayLimit       = 10
	portalSMSTenantDayLimit = 1000
	portalSMSExpireMinutes  = 5
	portalSMSMaxAttempts    = 5
	portalSMSResendInterval = 60
	// 平台发件账户：通过测试投递函数接收邮件验证码。
	portalSMTPHost = "smtp.apisweep.example"
	portalSMTPPort = 465
	portalSMTPFrom = "noreply@apisweep.example"
	// 图形验证码：用已知答案出题（captcha.IssueForTest），提交时照答。
	portalCaptchaAnswer = "SWEEP"
)

type portalSMS struct{}

var portalSMSReady perSweep[portalSMS]

func configureSweepSMS(c *caseCtx) {
	c.mustCall("POST /admin/notification-center/channels/update", c.env().tenant, request{body: map[string]any{
		"channel": "sms", "status": 1, "provider": "http", "endpoint": portalSMSEndpoint, "token": portalSMSToken}})
}

func newSMSTemplate(c *caseCtx, name string) string {
	tpl := c.mustCall("POST /admin/sms/template/create", c.env().tenant, request{body: map[string]any{
		"code": newPortalUsername("sms_tpl"), "name": name, "content": portalSMSTemplate, "status": 1}})
	return dataString(tpl, "id")
}

// ensureSMSLogin 在测试租户后台按真实流程开启会员短信登录：保存短信渠道（通用 HTTP 网关）、新建验证码模板，
// 再读出当前配置版本保存短信登录配置。测试数据没有短信渠道（渠道配置是信封密文，SQL 造不出）。
func ensureSMSLogin(c *caseCtx) {
	portalSMSReady.get(c, func() *portalSMS {
		e := c.env()
		configureSweepSMS(c)
		templateID := newSMSTemplate(c, "接口巡检-会员验证码")
		current := c.mustCall("GET /admin/member/sms-login/config", e.tenant, request{})
		c.mustCall("POST /admin/member/sms-login/config/update", e.tenant, request{body: map[string]any{"enabled": true, "allowRegistration": true,
			"templateId": templateID, "version": current["version"], "allowedPrefixes": []any{portalSMSPrefix},
			"hourLimit": portalSMSHourLimit, "dayLimit": portalSMSDayLimit, "tenantDayLimit": portalSMSTenantDayLimit,
			"codeExpireMinutes": portalSMSExpireMinutes, "maxAttempts": portalSMSMaxAttempts, "resendIntervalSeconds": portalSMSResendInterval}})
		return &portalSMS{}
	})
}

// caseSMSSend 发登录验证码：号码带国家区号（E.164），请求编号 16 位以上，challenge 是浏览器保管的凭证摘要。
func caseSMSSend(c *caseCtx, req *request) {
	ensureSMSLogin(c)
	_, challenge := newVerifier()
	req.body = map[string]any{"phone": newSweepPhone(), "purpose": "login", "requestId": newPortalUsername("sms_request"), "challenge": challenge}
	req.as = &c.env().tenantAn
}

// caseForgotSend 按账号用邮件找回巡检会员的密码。发送前必须答对图形验证码，验证码只以图片下发，
// 所以用已知答案出一张（captcha.IssueForTest，和接口出的题存法一样）。
func caseForgotSend(c *caseCtx, req *request) {
	ensurePlatformSMTP(c)
	username := c.value("SELECT username FROM shared.tenant_member WHERE tenant_id = $1 AND id = $2", testTenant, testMemberID)
	*req = forgotMail(c, username)
}

func forgotMail(c *caseCtx, username string) request {
	challenge, err := captcha.IssueForTest(c.s.t.Context(), portalCaptchaAnswer)
	if err != nil {
		c.s.t.Fatal(err)
	}
	return request{as: &c.env().tenantAn, body: map[string]any{"channel": "email", "username": username, "captchaId": challenge.ID, "captchaAnswer": portalCaptchaAnswer}}
}

type portalSMTP struct{}

var portalSMTPReady perSweep[portalSMTP]

// ensurePlatformSMTP 在平台系统配置里填发件服务器（巡检按正式启动顺序起服务，平台发件账户的来源已接好）。
// 测试进程将投递的验证码暂存在内存。
func ensurePlatformSMTP(c *caseCtx) {
	portalSMTPReady.get(c, func() *portalSMTP {
		c.mustCall("POST /admin/config/settings", c.env().platform, request{body: map[string]any{"values": map[string]any{
			systemconfig.MailSMTPHostKey: portalSMTPHost, systemconfig.MailSMTPPortKey: portalSMTPPort,
			systemconfig.MailSMTPFromKey: portalSMTPFrom, systemconfig.MailSMTPTLSModeKey: "tls"}}})
		return &portalSMTP{}
	})
}

// caseEmailCode 给自己注册的会员的新邮箱发验证码：先配好平台发件账户，再用密码再验证拿更换邮箱的许可。
func caseEmailCode(c *caseCtx, req *request) {
	ensurePlatformSMTP(c)
	m := newPortalMember(c, "emailcode")
	req.body = map[string]any{"grant": reauthGrant(c, m, "change_email"), "email": m.username + "@example.com"}
	req.as = &m.who
}

var sweepPhoneSeq atomic.Int64

func newSweepPhone() string {
	return fmt.Sprintf("+86171%08d", sweepPhoneSeq.Add(1))
}

// 每条流程使用独立号码，发送和验证必须由同一会话持有相同的浏览器证明。
func smsProof(c *caseCtx, who identity, purpose string) request {
	ensureSMSLogin(c)
	phone := newSweepPhone()
	verifier, challenge := newVerifier()
	sent := c.mustCall("POST /member/sms/send", who, request{body: map[string]any{"phone": phone, "purpose": purpose, "requestId": newPortalUsername("sms_proof"), "challenge": challenge}})
	return request{as: &who, body: map[string]any{"challengeId": sent["challengeId"], "verifier": verifier, "code": c.deliveredCode(phone)}}
}

func caseSMSVerify(c *caseCtx, req *request) {
	*req = smsProof(c, c.env().tenantAn, "login")
}

func caseSMSRegister(c *caseCtx, req *request) {
	proof := smsProof(c, c.env().tenantAn, "login")
	verified := c.mustCall("POST /member/sms/verify", *proof.as, proof)
	req.as = proof.as
	req.body = consent(c)
	req.body["grant"], req.body["challengeId"], req.body["verifier"] = verified["grant"], proof.body["challengeId"], proof.body["verifier"]
}

func phoneWrite(c *caseCtx, m portalMember, action string) request {
	proof := smsProof(c, m.who, action)
	verified := c.mustCall("POST /member/sms/verify", m.who, proof)
	return request{as: &m.who, body: map[string]any{"grant": reauthGrant(c, m, action), "challengeId": proof.body["challengeId"], "newGrant": verified["grant"]}}
}

func casePhoneBind(c *caseCtx, req *request) {
	*req = phoneWrite(c, newPortalMember(c, "phone"), "bind_phone")
}

func memberWithPhone(c *caseCtx) portalMember {
	m := newPortalMember(c, "bound")
	c.mustCall("POST /member/phone/bind", m.who, phoneWrite(c, m, "bind_phone"))
	// 绑定会使旧会话失效。
	return loginPortalMember(c, m.username)
}

func casePhoneChange(c *caseCtx, req *request) {
	*req = phoneWrite(c, memberWithPhone(c), "change_phone")
}

func casePhoneUnbind(c *caseCtx, req *request) {
	m := memberWithPhone(c)
	req.as = &m.who
	req.body = map[string]any{"grant": reauthGrant(c, m, "unbind_phone")}
}

func emailChange(c *caseCtx, m portalMember) request {
	ensurePlatformSMTP(c)
	email := m.username + "@example.com"
	body := map[string]any{"grant": reauthGrant(c, m, "change_email"), "email": email}
	c.mustCall("POST /member/email/code", m.who, request{body: body})
	body["code"] = c.deliveredCode(passwordreset.RealmMemberEmail + "/" + email)
	return request{as: &m.who, body: body}
}

func caseEmailChange(c *caseCtx, req *request) {
	*req = emailChange(c, newPortalMember(c, "emailchange"))
}

func caseForgotReset(c *caseCtx, req *request) {
	m := newPortalMember(c, "reset")
	change := emailChange(c, m)
	c.mustCall("POST /member/email/change", m.who, change)
	send := forgotMail(c, m.username)
	c.mustCall("POST /member/password/forgot/send", *send.as, send)
	req.as = send.as
	req.body = map[string]any{"channel": "email", "username": m.username, "newPassword": portalNewPassword, "code": c.deliveredCode(passwordreset.RealmMember + "/" + change.body["email"].(string))}
}
