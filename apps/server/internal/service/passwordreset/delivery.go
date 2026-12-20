package passwordreset

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/i18n"
	"vogo/internal/library/notification"
	"vogo/internal/library/safelog"
	smsservice "vogo/internal/service/sms"
)

// 验证码的投递方式。
const (
	ChannelEmail = "email"
	ChannelSMS   = "sms"
)

// deliveryTimeout 是后台投递一次验证码的总时限，覆盖短信发送记录的读写和服务商调用。
const deliveryTimeout = 30 * time.Second

// smsRequestKind 是验证码短信发送记录请求标识里的场景名（sys:pwreset:<记录 ID>）。
const smsRequestKind = "pwreset"

// Options 是租户当前可用的找回方式，只反映投递通道是否配置好，不含任何账号信息。
type Options struct {
	Email bool
	SMS   bool
}

// Delivery 是一次验证码投递：Realm 决定邮件内容（找回密码或验证邮箱），Receiver 是邮箱或手机号，Code 是验证码明文。
// Receiver 和 Code 都不得写日志。
type Delivery struct {
	Realm    string
	TenantID string
	Channel  string
	Receiver string
	Code     string
}

// ChannelOptions 返回租户可用的找回方式：邮件用平台 SMTP 配置，短信用租户短信渠道和「找回密码」模板。
// 租户不存在或读取失败时该方式视为不可用。
func ChannelOptions(ctx context.Context, tenantID string) Options {
	smsReady, err := smsservice.VerificationCodeSMSReady(ctx, tenantID, smsservice.PasswordResetTemplateCode)
	if err != nil {
		smsReady = false
	}
	return Options{Email: notification.PlatformEmailReady(ctx), SMS: smsReady}
}

// Deliver 在后台投递验证码，不等待发送结果：响应时间不随账号是否存在、通道快慢而变化。
// 通道未配置或发送失败只记服务端错误日志，日志不含收件人和验证码。
func Deliver(ctx context.Context, delivery Delivery) {
	detached := context.WithoutCancel(ctx)
	go func() {
		sendCtx, cancel := context.WithTimeout(detached, deliveryTimeout)
		defer cancel()
		if err := Send(sendCtx, delivery); err != nil {
			g.Log().Errorf(sendCtx, "验证码投递失败 realm=%s tenant=%s channel=%s: %s",
				delivery.Realm, delivery.TenantID, delivery.Channel, safelog.DiagnosticError(err))
		}
	}()
}

// Send 同步发送一条验证码。
func Send(ctx context.Context, delivery Delivery) error {
	switch delivery.Channel {
	case ChannelEmail:
		subject, content := emailMessage(ctx, delivery.Realm, delivery.Code)
		return notification.SendEmail(ctx, delivery.Receiver, subject, content)
	case ChannelSMS:
		if delivery.Realm == RealmMemberEmail {
			return gerror.New("验证邮箱只能发送邮件")
		}
		return smsservice.SendVerificationCode(ctx, delivery.TenantID, smsRequestKind, smsservice.PasswordResetTemplateCode, delivery.Receiver, delivery.Code)
	}
	return gerror.New("不支持的找回方式")
}

// EmailReady 返回平台邮件服务是否可用：找回密码的邮件方式和会员验证邮箱都依赖它。
func EmailReady(ctx context.Context) bool {
	return notification.PlatformEmailReady(ctx)
}

// emailMessage 按用途生成验证码邮件的标题和正文。收件人就是发起请求的人，按请求语言生成
// （Deliver 在后台投递时保留了请求上下文里的语言）。
func emailMessage(ctx context.Context, realm, code string) (string, string) {
	params := i18n.Params{"code": code, "minutes": int(CodeTTL / time.Minute)}
	if realm == "admin_invite" || realm == "member_invite" {
		return i18n.T(ctx, "password_reset.invite_subject", nil), i18n.T(ctx, "password_reset.invite_content", params)
	}
	if realm == "admin_verify_email" {
		return i18n.T(ctx, "password_reset.email_verify_subject", nil), i18n.T(ctx, "password_reset.admin_verify_content", params)
	}
	if realm == RealmMemberEmail {
		return i18n.T(ctx, "password_reset.email_verify_subject", nil), i18n.T(ctx, "password_reset.email_verify_content", params)
	}
	return i18n.T(ctx, "password_reset.email_reset_subject", nil), i18n.T(ctx, "password_reset.email_reset_content", params)
}
