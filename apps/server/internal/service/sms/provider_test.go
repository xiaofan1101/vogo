package sms

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/entity"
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
		err := ValidateSmsProviderSend(test.provider, test.templateID, test.signature, test.phone)
		if (err == nil) != test.valid {
			t.Errorf("ValidateSmsProviderSend(%+v) = %v, want valid=%v", test, err, test.valid)
		}
	}
}

// 腾讯云按位置引用变量：按模板内容里首次出现的顺序返回、去重；原有的排序结果不变。
func TestSmsTemplateVariablesInOrderFollowsFirstOccurrence(t *testing.T) {
	content := "您好 {{ name }}，验证码 {{code}}，{{name}} 请勿泄露；忽略 {{ Bad }}"
	if got := strings.Join(SmsTemplateVariablesInOrder(content), ","); got != "name,code" {
		t.Fatalf("ordered variables = %s", got)
	}
	if got := strings.Join(SmsTemplateVariables(content), ","); got != "code,name" {
		t.Fatalf("sorted variables = %s", got)
	}
	if got := SmsTemplateVariablesInOrder("固定内容"); got == nil || len(got) != 0 {
		t.Fatalf("a template without variables must return an empty list, got %#v", got)
	}
}

// 未选服务商或配置不完整时明确失败，不发出请求。
func TestSendSMSWithChannelRejectsIncompleteConfiguration(t *testing.T) {
	prepared := SmsPreparedSend{RequestID: "sys:auth:1", ProviderTemplateID: "SMS_1", Signature: "Vogo"}
	for _, channel := range []model.NotificationChannelInput{
		{Provider: ""},
		{Provider: "http", Endpoint: "https://sms.example.invalid/send"},
		{Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey", ApiHost: "dysmsapi.aliyuncs.com"},
		{Provider: "tencent", AccessKeyId: "AKIDfixture", AccessKeySecret: "secret", Region: "ap-guangzhou"},
	} {
		_, err := SendSMSWithChannel(context.Background(), prepared, "+8613800000000", channel, time.Second)
		if err == nil || SmsDeliveryOutcomeUnknown(err) {
			t.Errorf("channel %+v: err = %v, want a definite failure", channel, err)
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

// smsRecordedErrorText 模拟发送记录的写入和读出：报错转成编码和参数写进 error、text_params 两列，再按查看人的语言渲染。
func smsRecordedErrorText(message i18n.Message, lang i18n.Lang) string {
	row := entity.SmsSendLog{Error: message.Key, TextParams: i18n.ParamsJSON(message.Params)}
	return smsLogErrorText(bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)}), row)
}

// 同一条发送记录的报错按查看人的语言显示：服务商名称、错误码、HTTP 状态都随记录保存。
func TestSmsRecordedErrorFollowsViewerLanguage(t *testing.T) {
	for _, test := range []struct {
		name   string
		err    error
		zh, en string
	}{
		{"provider-code", smsSendFailed(smsProviderNameTencent, smsProviderCode("LimitExceeded.PhoneNumberDailyLimit")),
			"腾讯云短信发送失败：LimitExceeded.PhoneNumberDailyLimit", "Sending through Tencent Cloud SMS failed: LimitExceeded.PhoneNumberDailyLimit."},
		{"unrecognized-code", smsSendFailed(smsProviderNameAliyun, smsProviderCode("bad code")),
			"阿里云短信发送失败：无法识别的错误码", "Sending through Alibaba Cloud SMS failed: unrecognized error code."},
		{"unknown-http-status", smsUnknownDelivery(smsProviderHTTPStatus(smsProviderNameHTTP, 503)),
			"短信 HTTP 网关服务返回 HTTP 503", "The SMS HTTP gateway service returned HTTP 503."},
		{"missing-variable", inputerror.Internal("sms.variable_missing", i18n.Params{"name": "code"}),
			"缺少短信模板变量：code", "The SMS template variable code is missing."},
		{"third-party-text", errors.New("dial tcp: i/o timeout"), "dial tcp: i/o timeout", "dial tcp: i/o timeout"},
	} {
		t.Run(test.name, func(t *testing.T) {
			message := SmsPublicMessage(test.err)
			if zh := smsRecordedErrorText(message, i18n.ZhCN); zh != test.zh {
				t.Fatalf("中文读出 = %q，期望 %q", zh, test.zh)
			}
			if en := smsRecordedErrorText(message, i18n.EnUS); en != test.en {
				t.Fatalf("English = %q, want %q", en, test.en)
			}
		})
	}
	if got := smsRecordedErrorText(SmsPublicMessage(nil), i18n.EnUS); got != "" {
		t.Fatalf("a successful send must have no error, got %q", got)
	}
	timeout := smsRecordedErrorText(i18n.M("sms.send_result_timeout_unconfirmed"), i18n.EnUS)
	if timeout != "The SMS send result was not confirmed in time. Reconcile it with the provider." {
		t.Fatalf("timeout reason = %q", timeout)
	}
}
