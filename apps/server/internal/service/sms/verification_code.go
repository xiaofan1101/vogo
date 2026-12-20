package sms

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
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

// systemSMS 是租户发系统短信所需的渠道和模板，读取时已核对可用。
type systemSMS struct {
	channel  model.NotificationChannelInput
	template entity.SmsTemplate
}

// verificationCodeTemplate 判断模板内容是否只含 {{code}} 一个变量。
func verificationCodeTemplate(content string) bool {
	variables := SmsTemplateVariables(content)
	return len(variables) == 1 && variables[0] == "code"
}

// loadSystemSMSTx 读取启用的短信渠道和指定编码的系统模板。渠道停用、配置无效、
// 模板缺失、停用或含其他变量时返回错误；错误信息不含任何配置值。
func loadSystemSMSTx(ctx context.Context, tx gdb.TX, tenant, templateCode string, noticeLang i18n.Lang) (*systemSMS, error) {
	_, channel, err := notificationchannel.NotificationChannelTx(ctx, tx, tenant, "sms")
	if err != nil {
		return nil, err
	}
	if channel.Status != 1 || notificationchannel.ValidateNotificationChannel(channel) != nil {
		return nil, gerror.New("租户短信渠道未启用或配置无效")
	}
	codes := []string{templateCode}
	// 同一租户的模板编码唯一，基础模板控制是否启用，可配独立的无变量译文和服务商模板号。
	if noticeLang != "" && noticeLang != i18n.ZhCN {
		codes = append(codes, templateCode+"."+strings.ToLower(string(noticeLang)))
	}
	var templates []entity.SmsTemplate
	if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenant, Status: 1}).WhereIn("code", codes).
		Fields("id,code,content,signature,provider_template_id").Scan(&templates); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	var template, translated entity.SmsTemplate
	for _, item := range templates {
		if item.Code == templateCode {
			template = item
		} else {
			translated = item
		}
	}
	if noticeLang != "" {
		if template.Id == 0 || !noticeTemplate(template.Content) || (translated.Id != 0 && !noticeTemplate(translated.Content)) {
			return nil, gerror.Newf("通知模板 %s 缺失、停用、为空或包含变量", templateCode)
		}
		if translated.Id != 0 {
			template = translated
		}
	} else if template.Id == 0 || !verificationCodeTemplate(template.Content) {
		return nil, gerror.Newf("短信模板 %s 缺失、停用或内容不是只含 {{code}}", templateCode)
	}
	return &systemSMS{channel: channel, template: template}, nil
}

func noticeTemplate(content string) bool {
	return strings.TrimSpace(content) != "" && !strings.Contains(content, "{{") && !strings.Contains(content, "}}") && len(SmsTemplateVariables(content)) == 0
}

// VerificationCodeSMSReady 报告租户能否发送指定编码的验证码短信。
func VerificationCodeSMSReady(ctx context.Context, tenant, templateCode string) (bool, error) {
	ready := false
	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		config, err := loadSystemSMSTx(ctx, tx, tenant, templateCode, "")
		ready = err == nil && config != nil
		return nil
	})
	return ready, err
}

// SendVerificationCode 用租户短信渠道发送一条验证码短信。kind 是发送记录请求标识里的小写场景名。
// 发送记录只保存打码后的内容和变量，验证码本身不落库、不写日志。
func SendVerificationCode(ctx context.Context, tenant, kind, templateCode, phone, code string) error {
	return sendSystemSMS(ctx, tenant, kind, templateCode, phone, map[string]string{"code": code}, map[string]string{"code": redactedCode}, "")
}

// SendNotice 只接受无变量的通知模板。模板按租户选择，发送记录不含完整手机号。
func SendNotice(ctx context.Context, tenant, templateCode, phone string, lang i18n.Lang) error {
	if lang == "" {
		lang = i18n.ZhCN
	}
	return sendSystemSMS(ctx, tenant, "notice", templateCode, phone, nil, map[string]string{}, lang)
}

func sendSystemSMS(ctx context.Context, tenant, kind, templateCode, phone string, variables, logged map[string]string, noticeLang i18n.Lang) error {
	phoneHash, err := HashSMSPhone(ctx, phone)
	if err != nil {
		return err
	}
	logID := snowflake.GenID()
	var prepared SmsPreparedSend
	var channel model.NotificationChannelInput
	err = tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		config, err := loadSystemSMSTx(ctx, tx, tenant, templateCode, noticeLang)
		if err != nil {
			return err
		}
		if err := smsprovider.ValidateSend(config.channel.Provider, config.template.ProviderTemplateId, config.template.Signature, phone); err != nil {
			return err
		}
		rendered, _, err := RenderSmsTemplate(config.template.Content, variables)
		if err != nil {
			return err
		}
		redacted, _, err := RenderSmsTemplate(config.template.Content, logged)
		if err != nil {
			return err
		}
		channel = config.channel
		prepared = SmsPreparedSend{LogID: logID, RequestID: SystemSmsRequestID(kind, logID), Provider: channel.Provider,
			TemplateCode: config.template.Code, ProviderTemplateID: config.template.ProviderTemplateId, Signature: config.template.Signature,
			Content: rendered, Variables: variables, VariableOrder: SmsTemplateVariablesInOrder(config.template.Content)}
		return pgmodel.RequireOne(dao.SmsSendLog.Ctx(ctx).TX(tx).Data(do.SmsSendLog{Id: logID, TenantId: tenant, RequestId: prepared.RequestID,
			TemplateId: config.template.Id, TemplateCode: config.template.Code, PhoneMasked: MaskSMSPhone(phone), PhoneHash: phoneHash,
			TemplateSnapshot: redacted, Variables: gjson.New(logged), Provider: channel.Provider, Status: "sending"}).Insert())
	})
	if err != nil {
		return err
	}
	messageID, sendErr := sendSMSToProvider(ctx, prepared, phone, channel, verificationCodeSendTimeout)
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
		return gerror.Wrap(sendErr, "系统短信发送失败")
	}
	return finishErr
}
