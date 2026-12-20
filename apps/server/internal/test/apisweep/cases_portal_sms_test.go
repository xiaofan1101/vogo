package apisweep

import (
	"context"

	"vogo/internal/library/captcha"
	systemconfig "vogo/internal/service/system/config"
)

// 要下发验证码的会员接口：发短信、找回密码发验证码、更换邮箱发验证码。验证码本身只经短信网关或邮件送达，
// 巡检里外连被挡住，后面要验证码的步骤登记为调不通；发送这一步按真实配置走完（发送结果记为失败）。

func init() {
	registerCases(map[string]caseFunc{
		"POST /member/sms/send":             caseSMSSend,
		"POST /member/password/forgot/send": caseForgotSend,
		"POST /member/email/code":           caseEmailCode,
	})
}

const (
	// portalSMSEndpoint 是短信渠道的通用 HTTP 网关地址：保存时要求 https 公网地址，发送时域名解析失败，短信记为发送失败。
	portalSMSEndpoint = "https://sms-gateway.apisweep.example/send"
	portalSMSToken    = "apisweep-sms-gateway-token"
	// portalSMSTemplate 是会员验证码短信模板：会员短信登录要求模板里只有 {{code}} 一个变量。
	portalSMSTemplate = "【接口巡检】验证码 {{code}}，5 分钟内有效。"
	portalSMSPrefix   = "+86"
	portalSMSPhone    = "+8617000000001"
	// 短信登录配置的额度和时限取后台允许范围内的常用值。
	portalSMSHourLimit      = 5
	portalSMSDayLimit       = 10
	portalSMSTenantDayLimit = 1000
	portalSMSExpireMinutes  = 5
	portalSMSMaxAttempts    = 5
	portalSMSResendInterval = 60
	// 平台发件账户：发件服务器域名解析失败，邮件发不出去。
	portalSMTPHost = "smtp.apisweep.example"
	portalSMTPPort = 465
	portalSMTPFrom = "noreply@apisweep.example"
	// 图形验证码：用已知答案出题（captcha.IssueForTest），提交时照答。
	portalCaptchaAnswer = "SWEEP"
)

type portalSMS struct{}

var portalSMSReady perSweep[portalSMS]

// ensureSMSLogin 在测试租户后台按真实流程开启会员短信登录：保存短信渠道（通用 HTTP 网关）、新建验证码模板，
// 再读出当前配置版本保存短信登录配置。测试数据没有短信渠道（渠道配置是信封密文，SQL 造不出）。
func ensureSMSLogin(c *caseCtx) {
	portalSMSReady.get(c, func() *portalSMS {
		e := c.env()
		c.call("POST /admin/notification-center/channels/update", e.tenant, request{body: map[string]any{"channel": "sms", "status": 1,
			"provider": "http", "endpoint": portalSMSEndpoint, "token": portalSMSToken}})
		template := c.call("POST /admin/sms/template/create", e.tenant, request{body: map[string]any{"code": newPortalUsername("sms_tpl"),
			"name": "接口巡检-会员验证码", "content": portalSMSTemplate, "status": 1}})
		current := dataMap(c.call("GET /admin/member/sms-login/config", e.tenant, request{}).Data)
		c.call("POST /admin/member/sms-login/config/update", e.tenant, request{body: map[string]any{"enabled": true, "allowRegistration": true,
			"templateId": dataString(dataMap(template.Data), "id"), "version": current["version"], "allowedPrefixes": []any{portalSMSPrefix},
			"hourLimit": portalSMSHourLimit, "dayLimit": portalSMSDayLimit, "tenantDayLimit": portalSMSTenantDayLimit,
			"codeExpireMinutes": portalSMSExpireMinutes, "maxAttempts": portalSMSMaxAttempts, "resendIntervalSeconds": portalSMSResendInterval}})
		return &portalSMS{}
	})
}

// caseSMSSend 发登录验证码：号码带国家区号（E.164），请求编号 16 位以上，challenge 是浏览器保管的凭证摘要。
func caseSMSSend(c *caseCtx, req *request) {
	ensureSMSLogin(c)
	_, challenge := newVerifier()
	req.body = map[string]any{"phone": portalSMSPhone, "purpose": "login", "requestId": newPortalUsername("sms_request"), "challenge": challenge}
	req.as = &c.env().tenantAn
}

// caseForgotSend 按账号用邮件找回巡检会员的密码。发送前必须答对图形验证码，验证码只以图片下发，
// 所以用已知答案出一张（captcha.IssueForTest，和接口出的题存法一样）。
func caseForgotSend(c *caseCtx, req *request) {
	e := c.env()
	challenge, err := captcha.IssueForTest(context.Background(), portalCaptchaAnswer)
	if err != nil {
		panic(err)
	}
	captchaID := challenge.ID
	username := c.value("SELECT username FROM shared.tenant_member WHERE tenant_id = $1 AND id = $2", testTenant, testMemberID)
	req.body = map[string]any{"channel": "email", "username": username, "captchaId": captchaID, "captchaAnswer": portalCaptchaAnswer}
	req.as = &e.tenantAn
}

type portalSMTP struct{}

var portalSMTPReady perSweep[portalSMTP]

// ensurePlatformSMTP 在平台系统配置里填发件服务器（巡检按正式启动顺序起服务，平台发件账户的来源已接好）。
// 发信时域名解析失败，邮件发不出去，只记错误日志。
func ensurePlatformSMTP(c *caseCtx) {
	portalSMTPReady.get(c, func() *portalSMTP {
		c.call("POST /admin/config/settings", c.env().platform, request{body: map[string]any{"values": map[string]any{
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
