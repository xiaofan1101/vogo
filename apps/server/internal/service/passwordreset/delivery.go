package passwordreset

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/notification"
	"vogo/internal/security/safelog"
	smsservice "vogo/internal/service/sms"
)

// 找回密码验证码的投递方式。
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

// Delivery 是一次验证码投递：Receiver 是邮箱或手机号，Code 是验证码明文。两者都不得写日志。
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
			g.Log().Errorf(sendCtx, "找回密码验证码投递失败 realm=%s tenant=%s channel=%s: %s",
				delivery.Realm, delivery.TenantID, delivery.Channel, safelog.PublicError(err, 300))
		}
	}()
}

// Send 同步发送一条找回密码验证码。
func Send(ctx context.Context, delivery Delivery) error {
	switch delivery.Channel {
	case ChannelEmail:
		subject, content := emailMessage(delivery.Code)
		return notification.SendEmail(ctx, delivery.Receiver, subject, content)
	case ChannelSMS:
		return smsservice.SendVerificationCode(ctx, delivery.TenantID, smsRequestKind, smsservice.PasswordResetTemplateCode, delivery.Receiver, delivery.Code)
	}
	return fmt.Errorf("不支持的找回方式")
}

// emailMessage 生成找回密码邮件的标题和正文。
func emailMessage(code string) (string, string) {
	minutes := int(CodeTTL / time.Minute)
	return "找回密码验证码", fmt.Sprintf("您正在找回登录密码，验证码是 %s，%d 分钟内有效，只能使用一次。\n如果不是您本人操作，请忽略本邮件，并留意账号安全。", code, minutes)
}
