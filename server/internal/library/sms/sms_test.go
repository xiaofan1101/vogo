package sms

import (
	"context"
	"strings"
	"testing"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
)

// 云短信要求带国家区号的号码：带 + 的按原样，00 开头视为国际冠码，11 位 1 开头视为中国大陆手机号，其他写法不发送。
func TestSmsE164PhoneConversion(t *testing.T) {
	for input, want := range map[string]string{
		"13800000000":       "+8613800000000",
		"+86 138-0000-0000": "+8613800000000",
		"008613800000000":   "+8613800000000",
		"+60 12-345 6789":   "+60123456789",
		"+852 1234 5678":    "+85212345678",
	} {
		got, err := smsE164Phone(input)
		if err != nil || got != want {
			t.Errorf("smsE164Phone(%q) = (%q, %v), want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"(010) 1234567", "8613800000000", "12345", "+0123456789", "+86138000000001234", ""} {
		if got, err := smsE164Phone(input); err == nil {
			t.Errorf("smsE164Phone(%q) = %q, want an error", input, got)
		}
	}
}

// 写发送记录前按服务商检查模板：阿里云要模板 CODE 和签名，腾讯云要模板 ID，通用网关不额外要求；未选服务商不发送。
func TestValidateSmsProviderSend(t *testing.T) {
	for _, test := range []struct {
		provider, templateID, signature, phone string
		valid                                  bool
	}{
		{"http", "", "", "(010) 1234567", true},
		{"aliyun", "SMS_1", "Vogo", "13800000000", true},
		{"aliyun", "", "Vogo", "13800000000", false},
		{"aliyun", "SMS_1", " ", "13800000000", false},
		{"aliyun", "SMS_1", "Vogo", "(010) 1234567", false},
		{"tencent", "449739", "", "+60123456789", true},
		{"tencent", "", "Vogo", "+8613800000000", false},
		{"", "SMS_1", "Vogo", "13800000000", false},
		{"other", "SMS_1", "Vogo", "13800000000", false},
	} {
		err := ValidateSend(test.provider, test.templateID, test.signature, test.phone)
		if (err == nil) != test.valid {
			t.Errorf("ValidateSend(%+v) = %v, want valid=%v", test, err, test.valid)
		}
	}
}

// 服务商错误码只保留字母、数字和 ._-，其他内容不写进发送记录。
func TestSmsProviderCodeKeepsOnlySafeCodes(t *testing.T) {
	if got := smsProviderCode(" isv.BUSINESS_LIMIT_CONTROL "); got != "isv.BUSINESS_LIMIT_CONTROL" {
		t.Fatalf("code = %q", got)
	}
	for _, code := range []string{"", "bad code", "13800000000:secret=abc", strings.Repeat("a", 65)} {
		if got, ok := smsProviderCode(code).(i18n.Message); !ok || got.Key != "sms.provider_code_unrecognized" {
			t.Fatalf("code %q was kept as %v", code, smsProviderCode(code))
		}
	}
}

func TestSmsDeliveryUnknownErrorClassification(t *testing.T) {
	uncertain := smsUnknownDelivery(assertiveTestError("transport failed"))
	if !DeliveryOutcomeUnknown(uncertain) {
		t.Fatal("ambiguous provider result must be classified as unknown")
	}
	if DeliveryOutcomeUnknown(assertiveTestError("configuration failed")) {
		t.Fatal("pre-flight provider failure must stay failed")
	}
}

// renderedText 按指定语言渲染发送报错转成的编码和参数，和发送记录读出时的显示一致。
func renderedText(message i18n.Message, lang i18n.Lang) string {
	return i18n.Render(bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)}), message)
}

// 服务商报错按查看人的语言显示：服务商名称、错误码、HTTP 状态都随记录保存。
func TestProviderErrorsFollowViewerLanguage(t *testing.T) {
	for _, test := range []struct {
		name   string
		err    error
		zh, en string
	}{
		{"provider-code", smsSendFailed(smsProviderNameTencent, "LimitExceeded.PhoneNumberDailyLimit", tencentSMSThrottledPrefix),
			"腾讯云短信发送失败：LimitExceeded.PhoneNumberDailyLimit", "Sending through Tencent Cloud SMS failed: LimitExceeded.PhoneNumberDailyLimit."},
		{"unrecognized-code", smsSendFailed(smsProviderNameAliyun, "bad code", aliyunSMSThrottledPrefix),
			"阿里云短信发送失败：无法识别的错误码", "Sending through Alibaba Cloud SMS failed: unrecognized error code."},
		{"unknown-http-status", smsUnknownDelivery(smsProviderHTTPStatus(smsProviderNameHTTP, 503)),
			"短信 HTTP 网关服务返回 HTTP 503", "The SMS HTTP gateway service returned HTTP 503."},
	} {
		t.Run(test.name, func(t *testing.T) {
			message := safelog.PublicMessage(test.err, 500)
			if zh := renderedText(message, i18n.ZhCN); zh != test.zh {
				t.Fatalf("中文 = %q，期望 %q", zh, test.zh)
			}
			if en := renderedText(message, i18n.EnUS); en != test.en {
				t.Fatalf("English = %q, want %q", en, test.en)
			}
		})
	}
}

type assertiveTestError string

func (e assertiveTestError) Error() string { return string(e) }
