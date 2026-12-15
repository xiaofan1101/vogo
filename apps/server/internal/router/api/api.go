// Package api 注册直接挂在 /api/v1 下、不需要后台登录的接口：健康检查、验证码、附件下载、租户公开配置、
// 支付回调、门户与会员、文档、配置中心客户端和任务触发。
package api

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/commerce"
	"vogo/internal/controller/admin/tenant"
	"vogo/internal/controller/api/attachment"
	"vogo/internal/controller/api/captcha"
	"vogo/internal/controller/api/config"
	content "vogo/internal/controller/api/content/v1"
	"vogo/internal/controller/api/docs"
	"vogo/internal/controller/api/health"
	"vogo/internal/controller/api/job"
	"vogo/internal/controller/api/member"
)

// Bind 注册 /api/v1 下的公开接口。
func Bind(group *ghttp.RouterGroup) {
	group.Bind(health.Health.Check)
	group.Bind(health.Health.Live)
	group.Bind(captcha.Captcha.Issue)
	group.Bind(attachment.Attachment.Download)
	group.Group("/tenant", func(group *ghttp.RouterGroup) {
		group.Bind(tenant.TenantPublic.Config)
	})
	group.Group("/payment", func(group *ghttp.RouterGroup) {
		group.Bind(commerce.Commerce.PaymentCallback)
		group.Bind(commerce.Commerce.AlipayCallback)
		group.Bind(commerce.Commerce.WechatPayCallback)
	})
	group.Bind(content.Portal.SiteConfig)
	group.Bind(content.Portal.Legal)
	group.Bind(content.Portal.LegalVersions)
	group.Bind(content.Portal.Home)
	group.Bind(content.Portal.ArticleList)
	group.Bind(content.Portal.ArticleDetail)
	group.Bind(member.Member.MemberRegister)
	group.Bind(member.Member.MemberLogin)
	group.Bind(member.Member.MemberProfile)
	group.Bind(member.Member.UpdateProfile)
	group.Bind(member.Member.ChangePassword)
	group.Bind(member.Member.PasswordForgotOptions)
	group.Bind(member.Member.PasswordForgotSend)
	group.Bind(member.Member.PasswordForgotReset)
	group.Bind(member.Member.Checkin)
	group.Bind(member.Member.CheckinStatus)
	group.Bind(member.Member.PointsLogs)
	group.Bind(member.Member.BalanceLogs)
	group.Bind(member.Member.Notices)
	group.Bind(member.Member.NoticeRead)
	group.Bind(member.Member.Menus)
	group.Bind(member.Member.AppleNotification)
	group.Bind(member.Member.AlipayNotification)
	group.Bind(member.Member.AuthOptions)
	group.Bind(member.Member.AuthStart)
	group.Bind(member.Member.AuthComplete)
	group.Bind(member.Member.AuthRegister)
	group.Bind(member.Member.AuthSecurity)
	group.Bind(member.Member.AuthLogout)
	group.Bind(member.Member.AuthBind)
	group.Bind(member.Member.AuthUnbind)
	group.Bind(member.Member.AuthSetPassword)
	group.Bind(member.Member.SMSSend)
	group.Bind(member.Member.SMSVerify)
	group.Bind(member.Member.MfaStatus)
	group.Bind(member.Member.MfaSetup)
	group.Bind(member.Member.MfaEnable)
	group.Bind(member.Member.MfaDisable)
	group.Bind(member.Member.MfaRecoveryCodes)
	group.Bind(member.Member.MfaVerify)
	group.Bind(member.Member.SMSRegister)
	group.Bind(member.Member.PhoneBind)
	group.Bind(member.Member.PhoneChange)
	group.Bind(member.Member.PhoneUnbind)
	group.Bind(member.Member.EmailCode)
	group.Bind(member.Member.EmailChange)
	group.Bind(member.Member.EmailUnbind)
	group.Bind(member.Member.AccountDelete)
	group.Bind(member.Member.QRStart)
	group.Bind(member.Member.QRMobileStart)
	group.Bind(member.Member.QRStatus)
	group.Bind(member.Member.QRCancel)
	group.Bind(member.Member.QRComplete)
	group.Bind(member.Member.QRRegister)
	group.Bind(member.Member.AuthReauth)
	group.Bind(member.Member.AuthJSAPI)
	group.Bind(member.Member.AuthEntry)
	group.Bind(member.Member.AuthCallback)
	group.Bind(member.Member.AuthAppleCallback)
	group.Bind(member.Member.AuthResume)
	group.Bind(member.Member.QRScan)
	group.Bind(member.Member.QRConfirm)
	group.Bind(member.Member.QRApprove)

	group.Bind(docs.Docs.Tree)
	group.Bind(docs.Docs.Documents)
	group.Bind(docs.Docs.Search)
	group.Bind(docs.Docs.Detail)
	group.Bind(config.Config.Get)
	group.Bind(config.Config.Raw)
	group.Bind(config.Config.Notifications)
	group.Bind(job.Job.Trigger)
}
