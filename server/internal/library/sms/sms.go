// Package sms 对接短信服务商：通用 HTTP 网关、阿里云、腾讯云，一家一个文件。这里只管签名、调用接口和解析结果；
// 模板、发送记录、验证码和限频等业务在 service/sms。
package sms

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

// 短信服务商标识，存在通知渠道配置里。
const (
	ProviderHTTP    = "http"
	ProviderAliyun  = "aliyun"
	ProviderTencent = "tencent"
)

// smsResponseMaxSize 是服务商响应的大小上限，超过视为响应无效。
const smsResponseMaxSize = 64 * 1024

// Config 是一个短信渠道的连接配置：HTTP 网关用 Endpoint、Token；阿里云用 AccessKey 和 APIHost；
// 腾讯云用 AccessKey、SdkAppID 和 Region。
type Config struct {
	Provider        string
	Endpoint        string
	Token           string
	AccessKeyID     string
	AccessKeySecret string
	APIHost         string
	SdkAppID        string
	Region          string
}

// Message 是一条要发送的短信。RequestID 用作服务商侧的幂等键；VariableOrder 是模板内容里变量首次出现的顺序，
// 腾讯云按此顺序填 TemplateParamSet。
type Message struct {
	RequestID          string
	TemplateCode       string
	ProviderTemplateID string
	Signature          string
	Content            string
	Variables          map[string]string
	VariableOrder      []string
}

// Send 按渠道配置的服务商发送一条短信，返回服务商消息 ID。
// 请求发出后的断开、超时、5xx 和无法解析的响应返回 DeliveryOutcomeUnknown 为真的错误，其他错误表示明确失败，
// 其中过一会儿再发可能成功的 DeliveryTemporary 为真。
func Send(ctx context.Context, config Config, message Message, phone string, timeout time.Duration) (string, error) {
	switch config.Provider {
	case ProviderHTTP:
		return sendHTTP(ctx, config, message, phone, timeout)
	case ProviderAliyun:
		return sendAliyunSMSWithConfig(ctx, message, phone, config, timeout)
	case ProviderTencent:
		return sendTencentSMSWithConfig(ctx, message, phone, config, timeout)
	}
	return "", inputerror.Internal("sms.provider_not_configured")
}

// NormalizePhone 只保留手机号里的数字和 +。
func NormalizePhone(phone string) string {
	var builder strings.Builder
	for _, char := range strings.TrimSpace(phone) {
		if char >= '0' && char <= '9' || char == '+' {
			builder.WriteRune(char)
		}
	}
	return builder.String()
}

var (
	smsE164Pattern = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
	// 服务商错误码只保留这些字符，避免把服务商返回的其他内容写进发送记录。
	smsProviderCodePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// ValidateSend 检查模板和号码是否满足服务商的要求：阿里云要求模板 CODE 和签名，
// 腾讯云要求模板 ID（国内短信的签名由腾讯云校验）；两家都要能换算成带国家区号的号码。
func ValidateSend(provider, providerTemplateID, signature, phone string) error {
	switch provider {
	case ProviderHTTP:
		return nil
	case ProviderAliyun:
		if strings.TrimSpace(providerTemplateID) == "" || strings.TrimSpace(signature) == "" {
			return inputerror.Invalid("sms.aliyun_template_required")
		}
	case ProviderTencent:
		if strings.TrimSpace(providerTemplateID) == "" {
			return inputerror.Invalid("sms.tencent_template_required")
		}
	default:
		return inputerror.Invalid("sms.provider_required")
	}
	_, err := smsE164Phone(phone)
	return err
}

// smsE164Phone 把手机号换算成 E.164 格式（+国家区号+号码）：带 + 的按原样，00 开头视为国际冠码，
// 11 位且以 1 开头的视为中国大陆手机号；其他写法无法确定国家区号，不发送。
func smsE164Phone(phone string) (string, error) {
	digits := NormalizePhone(phone)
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
		return "", inputerror.Invalid("sms.phone_country_code_required")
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

// smsSendFailed 是服务商明确拒绝发送的报错，code 是服务商返回的错误码。接口限流（throttledPrefix 开头的错误码）时短信没有发出，
// 过一会儿可以再发；单个号码的发送限额不算，十几秒后再发一样会被拒绝。
func smsSendFailed(provider i18n.Message, code, throttledPrefix string) error {
	failure := inputerror.Internal("sms.provider_send_failed", i18n.Params{"provider": provider, "code": smsProviderCode(code)})
	if strings.HasPrefix(code, throttledPrefix) {
		return &smsDeliveryTemporaryError{err: failure}
	}
	return failure
}

// smsSendFailedHTTP 是服务商返回非成功的 HTTP 状态、又没有可用错误码时的报错。
func smsSendFailedHTTP(provider i18n.Message, status int) error {
	failure := inputerror.Internal("sms.provider_send_failed_http", i18n.Params{"provider": provider, "status": status})
	if status == http.StatusTooManyRequests {
		return &smsDeliveryTemporaryError{err: failure}
	}
	return failure
}

// smsRedirected 是服务商要求跳转（3xx）的报错：短信没有发出，把接入地址改成跳转后的地址之前重发没有用。
func smsRedirected(provider i18n.Message, status int) error {
	return inputerror.Internal("sms.provider_redirected", i18n.Params{"provider": provider, "status": status})
}

// smsRequestFailed 是没有收到服务商响应的报错：请求确定没有发出的是明确失败，其余的标记为结果未确认。
func smsRequestFailed(provider i18n.Message, err error) error {
	if !outboundhttp.IsNotSent(err) {
		return smsUnknownDelivery(smsProviderError("sms.provider_request_failed", provider))
	}
	if outboundhttp.IsBlocked(err) {
		return inputerror.Internal("sms.endpoint_unsafe")
	}
	failure := smsProviderError("sms.provider_unreachable", provider)
	if outboundhttp.IsRetryable(err) {
		return &smsDeliveryTemporaryError{err: failure}
	}
	return failure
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

// smsDeliveryTemporaryError 标记短信确定没有发出、过一会儿再发可能成功的失败。
type smsDeliveryTemporaryError struct {
	err error
}

func (e *smsDeliveryTemporaryError) Error() string { return e.err.Error() }
func (e *smsDeliveryTemporaryError) Unwrap() error { return e.err }

// DeliveryTemporary 报告短信是否确定没有发出、过一会儿再发可能成功：连不上服务商，或服务商说请求太频繁。
func DeliveryTemporary(err error) bool {
	var temporary *smsDeliveryTemporaryError
	return errors.As(err, &temporary)
}

// DeliveryOutcomeUnknown 报告发送结果是否未确认：请求发出后的断开、超时、5xx 和无法解析的响应都无法确定短信是否已发出，
// 调用方要按「待对账」处理，不能当作失败重发。
func DeliveryOutcomeUnknown(err error) bool {
	var unknown *smsDeliveryUnknownError
	return errors.As(err, &unknown)
}

// smsOutboundClient 返回受项目出站地址策略保护的 HTTP 客户端（内网地址只放行后台配置的部署允许访问的内网地址和网段）。
func smsOutboundClient(timeout time.Duration) *http.Client {
	return outboundhttp.NewClient(outboundhttp.DeploymentPolicy(), timeout)
}

// readSMSResponse 读取并关闭服务商响应，超过 smsResponseMaxSize 视为响应无效。
func readSMSResponse(response *http.Response) ([]byte, error) {
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, smsResponseMaxSize+1))
	if err != nil {
		return nil, err
	}
	if len(body) > smsResponseMaxSize {
		return nil, gerror.New("SMS response is too large")
	}
	return body, nil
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
