package sms

import (
	"context"
	"time"

	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
	smsprovider "vogo/internal/library/sms"
	"vogo/internal/model"
)

// sendSMSToProvider 是发送短信时调用服务商的入口；测试换成假的服务商，用来计数和控制返回结果。
var sendSMSToProvider = SendSMSWithChannel

// SendSMSWithChannel 按通知渠道配置的服务商发送一条短信，返回服务商消息 ID；签名和调用接口在 library/sms。
// 网络错误、超时、5xx 和无法解析的响应返回 smsprovider.DeliveryOutcomeUnknown 为真的错误，其他错误表示明确失败。
func SendSMSWithChannel(ctx context.Context, prepared SmsPreparedSend, phone string, channel model.NotificationChannelInput, timeout time.Duration) (string, error) {
	config := smsprovider.Config{
		Provider:        channel.Provider,
		Endpoint:        channel.Endpoint,
		Token:           channel.Token,
		AccessKeyID:     channel.AccessKeyId,
		AccessKeySecret: channel.AccessKeySecret,
		APIHost:         channel.ApiHost,
		SdkAppID:        channel.SdkAppId,
		Region:          channel.Region,
	}
	message := smsprovider.Message{
		RequestID:          prepared.RequestID,
		TemplateCode:       prepared.TemplateCode,
		ProviderTemplateID: prepared.ProviderTemplateID,
		Signature:          prepared.Signature,
		Content:            prepared.Content,
		Variables:          prepared.Variables,
		VariableOrder:      prepared.VariableOrder,
	}
	return smsprovider.Send(ctx, config, message, phone, timeout)
}

// SmsPublicMessage 把发送报错转成写入发送记录的编码和参数（error、text_params 两列），读出时按查看人的语言渲染：
// 不带堆栈和 SQL，第三方原文单行、最多 500 个字符。服务商的失败只记错误码，不记服务商返回的说明文字（其中可能带有请求参数）。
// 没有报错时返回空编码和空参数。
func SmsPublicMessage(err error) i18n.Message {
	return safelog.PublicMessage(err, 500)
}
