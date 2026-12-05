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

	"vogo/internal/model"
	"vogo/internal/security/outboundhttp"
	"vogo/internal/security/safelog"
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
	return "", fmt.Errorf("短信服务商未配置")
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

// smsProviderCode 返回可以写进发送记录的服务商错误码。
func smsProviderCode(code string) string {
	code = strings.TrimSpace(code)
	if !smsProviderCodePattern.MatchString(code) {
		return "无法识别的错误码"
	}
	return code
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
		return nil, fmt.Errorf("SMS endpoint is unsafe")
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

// SmsPublicError 是写入发送记录、展示给前端的错误：不带堆栈和 SQL，单行，最多 500 个字符。
// 服务商的失败只记错误码，不记服务商返回的说明文字（其中可能带有请求参数）。
func SmsPublicError(err error) string {
	return safelog.PublicError(err, 500)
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
