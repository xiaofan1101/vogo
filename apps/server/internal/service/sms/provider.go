package sms

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	notificationchannel "vogo/internal/service/notification/channel"
)

var (
	smsE164Pattern = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
	// 服务商错误码只保留这些字符，避免把服务商返回的其他内容写进发送记录。
	smsProviderCodePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// SendSMSWithChannel 按渠道配置的服务商发送一条短信，返回服务商消息 ID。
// 网络错误、超时、5xx 和无法解析的响应返回 SmsDeliveryOutcomeUnknown 为真的错误，其他错误表示明确失败。
func SendSMSWithChannel(ctx context.Context, prepared SmsPreparedSend, phone string, channel model.NotificationChannelInput, timeout time.Duration) (string, error) {
	switch channel.Provider {
	case notificationchannel.SMSProviderHTTP:
		return SendSMSHTTPWithConfig(ctx, prepared, phone, channel.Endpoint, channel.Token, timeout)
	case notificationchannel.SMSProviderAliyun:
		return sendAliyunSMSWithConfig(ctx, prepared, phone, channel, timeout)
	case notificationchannel.SMSProviderTencent:
		return sendTencentSMSWithConfig(ctx, prepared, phone, channel, timeout)
	}
	return "", inputerror.Internal("sms.provider_not_configured")
}

// ValidateSmsProviderSend 检查模板和号码是否满足服务商的要求：阿里云要求模板 CODE 和签名，
// 腾讯云要求模板 ID（国内短信的签名由腾讯云校验）；两家都要能换算成带国家区号的号码。
func ValidateSmsProviderSend(provider, providerTemplateID, signature, phone string) error {
	switch provider {
	case notificationchannel.SMSProviderHTTP:
		return nil
	case notificationchannel.SMSProviderAliyun:
		if strings.TrimSpace(providerTemplateID) == "" || strings.TrimSpace(signature) == "" {
			return smsInputError("sms.aliyun_template_required")
		}
	case notificationchannel.SMSProviderTencent:
		if strings.TrimSpace(providerTemplateID) == "" {
			return smsInputError("sms.tencent_template_required")
		}
	default:
		return smsInputError("sms.provider_required")
	}
	_, err := smsE164Phone(phone)
	return err
}

// smsE164Phone 把手机号换算成 E.164 格式（+国家区号+号码）：带 + 的按原样，00 开头视为国际冠码，
// 11 位且以 1 开头的视为中国大陆手机号；其他写法无法确定国家区号，不发送。
func smsE164Phone(phone string) (string, error) {
	digits := normalizeSMSPhone(phone)
	candidate := ""
	switch {
	case strings.HasPrefix(digits, "+"):
		candidate = digits
	case strings.HasPrefix(digits, "00"):
		candidate = "+" + digits[2:]
	case len(digits) == 11 && digits[0] == '1':
		candidate = "+86" + digits
	}
	if !smsE164Pattern.MatchString(candidate) {
		return "", smsInputError("sms.phone_country_code_required")
	}
	return candidate, nil
}

// 服务商在发送记录报错里的名称，作为报错文案的 provider 参数。
var (
	smsProviderNameHTTP    = i18n.M("sms.provider_name_http")
	smsProviderNameAliyun  = i18n.M("sms.provider_name_aliyun")
	smsProviderNameTencent = i18n.M("sms.provider_name_tencent")
)

// smsProviderCode 返回可以写进发送记录的服务商错误码，作为报错文案的 code 参数：
// 格式不对的换成「无法识别的错误码」（按查看人的语言渲染），不把服务商返回的其他内容写进记录。
func smsProviderCode(code string) any {
	code = strings.TrimSpace(code)
	if !smsProviderCodePattern.MatchString(code) {
		return i18n.M("sms.provider_code_unrecognized")
	}
	return code
}

// smsSendFailed 是服务商明确拒绝发送的报错：code 是 smsProviderCode 处理过的错误码。
func smsSendFailed(provider i18n.Message, code any) error {
	return inputerror.Internal("sms.provider_send_failed", i18n.Params{"provider": provider, "code": code})
}

// smsSendFailedHTTP 是服务商返回非成功的 HTTP 状态、又没有可用错误码时的报错。
func smsSendFailedHTTP(provider i18n.Message, status int) error {
	return inputerror.Internal("sms.provider_send_failed_http", i18n.Params{"provider": provider, "status": status})
}

// smsProviderHTTPStatus 是服务商返回 5xx 的报错，调用方再标记为结果未确认。
func smsProviderHTTPStatus(provider i18n.Message, status int) error {
	return inputerror.Internal("sms.provider_http_status", i18n.Params{"provider": provider, "status": status})
}

// smsResultUnconfirmed 是服务商返回超时、内部错误类错误码的报错，调用方再标记为结果未确认。
// code 取自预先列出的错误码，不是服务商的原文。
func smsResultUnconfirmed(provider i18n.Message, code string) error {
	return inputerror.Internal("sms.provider_result_unconfirmed", i18n.Params{"provider": provider, "code": code})
}

// smsProviderError 是只带服务商名称的发送报错（配置不完整、请求失败、响应无效等）。
func smsProviderError(key string, provider i18n.Message) error {
	return inputerror.Internal(key, i18n.Params{"provider": provider})
}

type smsDeliveryUnknownError struct {
	err error
}

func (e *smsDeliveryUnknownError) Error() string { return e.err.Error() }
func (e *smsDeliveryUnknownError) Unwrap() error { return e.err }

func smsUnknownDelivery(err error) error {
	return &smsDeliveryUnknownError{err: err}
}

func SmsDeliveryOutcomeUnknown(err error) bool {
	var unknown *smsDeliveryUnknownError
	return errors.As(err, &unknown)
}

// smsOutboundClient 返回受项目出站地址策略保护的 HTTP 客户端，先校验目标地址。
func smsOutboundClient(ctx context.Context, rawURL string, timeout time.Duration) (*http.Client, error) {
	policy, err := outboundhttp.NewPolicy(
		g.Cfg().MustGet(ctx, "security.outboundHttp.allowedPrivateOrigins").Strings(),
		g.Cfg().MustGet(ctx, "security.outboundHttp.allowedPrivateCidrs").Strings(),
	)
	if err != nil {
		return nil, err
	}
	if err = policy.ValidateURL(ctx, rawURL); err != nil {
		return nil, inputerror.Internal("sms.endpoint_unsafe")
	}
	return outboundhttp.NewClient(policy, timeout), nil
}

// readSMSResponse 读取并关闭服务商响应，超过 smsResponseMaxSize 视为响应无效。
func readSMSResponse(response *http.Response) ([]byte, error) {
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, smsResponseMaxSize+1))
	if err != nil {
		return nil, err
	}
	if len(body) > smsResponseMaxSize {
		return nil, fmt.Errorf("SMS response is too large")
	}
	return body, nil
}

// SmsPublicMessage 把发送报错转成写入发送记录的编码和参数（error、text_params 两列），读出时按查看人的语言渲染：
// 不带堆栈和 SQL，第三方原文单行、最多 500 个字符。服务商的失败只记错误码，不记服务商返回的说明文字（其中可能带有请求参数）。
// 没有报错时返回空编码和空参数。
func SmsPublicMessage(err error) i18n.Message {
	return safelog.PublicMessage(err, 500)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(message))
	return mac.Sum(nil)
}
