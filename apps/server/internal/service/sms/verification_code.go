package sms

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/logforward"
	"vogo/internal/library/pgmodel"
	smsprovider "vogo/internal/library/sms"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/utility/snowflake"
)

// PasswordResetTemplateCode 是「找回密码」短信场景的模板编码。租户在短信模板里新建这个编码的启用模板，
// 内容只含 {{code}} 一个变量，并配好短信渠道，后台用户和会员才能用短信找回密码。
const PasswordResetTemplateCode = "password_reset"

// verificationCodeSendTimeout 是调用短信服务商的超时时间，与会员登录验证码一致。
const verificationCodeSendTimeout = 10 * time.Second

// redactedCode 代替验证码写进发送记录，记录里看不到验证码本身。
const redactedCode = "[REDACTED]"

// verificationCodeSMS 是租户发验证码短信所需的渠道和模板，读取时已核对可用。
type verificationCodeSMS struct {
	channel  model.NotificationChannelInput
	template entity.SmsTemplate
}

// verificationCodeTemplate 判断模板内容是否只含 {{code}} 一个变量。
func verificationCodeTemplate(content string) bool {
	variables := SmsTemplateVariables(content)
	return len(variables) == 1 && variables[0] == "code"
}

// loadVerificationCodeSMSTx 读取租户的短信渠道和指定编码的验证码模板。渠道停用、配置无效、
// 模板缺失、停用或含其他变量时返回错误；错误信息不含任何配置值。
func loadVerificationCodeSMSTx(ctx context.Context, tx gdb.TX, tenant, templateCode string) (*verificationCodeSMS, error) {
	_, channel, err := notificationchannel.NotificationChannelTx(ctx, tx, tenant, "sms")
	if err != nil {
		return nil, err
	}
	if channel.Status != 1 || notificationchannel.ValidateNotificationChannel(channel) != nil {
		return nil, fmt.Errorf("租户短信渠道未启用或配置无效")
	}
	var template entity.SmsTemplate
	if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenant, Code: templateCode, Status: 1}).
		Fields("id,code,content,signature,provider_template_id").Scan(&template); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if template.Id == 0 || !verificationCodeTemplate(template.Content) {
		return nil, fmt.Errorf("短信模板 %s 缺失、停用或内容不是只含 {{code}}", templateCode)
	}
	return &verificationCodeSMS{channel: channel, template: template}, nil
}

// VerificationCodeSMSReady 报告租户能否发送指定编码的验证码短信。
func VerificationCodeSMSReady(ctx context.Context, tenant, templateCode string) (bool, error) {
	ready := false
	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		config, err := loadVerificationCodeSMSTx(ctx, tx, tenant, templateCode)
		ready = err == nil && config != nil
		return nil
	})
	return ready, err
}

// SendVerificationCode 用租户短信渠道发送一条验证码短信。kind 是发送记录请求标识里的小写场景名。
// 发送记录只保存打码后的内容和变量，验证码本身不落库、不写日志。
func SendVerificationCode(ctx context.Context, tenant, kind, templateCode, phone, code string) error {
	phoneHash, err := HashSMSPhone(ctx, phone)
	if err != nil {
		return err
	}
	logID := snowflake.GenID()
	var prepared SmsPreparedSend
	var channel model.NotificationChannelInput
	err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		config, err := loadVerificationCodeSMSTx(ctx, tx, tenant, templateCode)
		if err != nil {
			return err
		}
		if err := smsprovider.ValidateSend(config.channel.Provider, config.template.ProviderTemplateId, config.template.Signature, phone); err != nil {
			return err
		}
		rendered, _, err := RenderSmsTemplate(config.template.Content, map[string]string{"code": code})
		if err != nil {
			return err
		}
		redacted, _, err := RenderSmsTemplate(config.template.Content, map[string]string{"code": redactedCode})
		if err != nil {
			return err
		}
		channel = config.channel
		prepared = SmsPreparedSend{LogID: logID, RequestID: SystemSmsRequestID(kind, logID), Provider: channel.Provider,
			TemplateCode: config.template.Code, ProviderTemplateID: config.template.ProviderTemplateId, Signature: config.template.Signature,
			Content: rendered, Variables: map[string]string{"code": code}, VariableOrder: SmsTemplateVariablesInOrder(config.template.Content)}
		return pgmodel.RequireOne(dao.SmsSendLog.Ctx(ctx).TX(tx).Data(do.SmsSendLog{Id: logID, TenantId: tenant, RequestId: prepared.RequestID,
			TemplateId: config.template.Id, TemplateCode: config.template.Code, PhoneMasked: MaskSMSPhone(phone), PhoneHash: phoneHash,
			TemplateSnapshot: redacted, Variables: gjson.New(map[string]string{"code": redactedCode}), Provider: channel.Provider, Status: "sending"}).Insert())
	})
	if err != nil {
		return err
	}
	messageID, sendErr := SendSMSWithChannel(ctx, prepared, phone, channel, verificationCodeSendTimeout)
	status := "sent"
	if sendErr != nil {
		status = "failed"
		if smsprovider.DeliveryOutcomeUnknown(sendErr) {
			status = "unknown"
		}
	}
	publicError := SmsPublicMessage(sendErr)
	finishErr := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		return pgmodel.RequireOne(dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenant, Id: logID, Status: "sending"}).
			Data(do.SmsSendLog{Status: status, ProviderMessageId: messageID, Error: publicError.Key, TextParams: i18n.ParamsJSON(publicError.Params), FinishedAt: gtime.Now()}).Update())
	})
	if finishErr == nil {
		logforward.MarkNew(ctx, tenant, logforward.SMS)
	}
	if sendErr != nil {
		return fmt.Errorf("验证码短信发送失败: %w", sendErr)
	}
	return finishErr
}
