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
	smsprovider "vogo/internal/library/sms"
	"vogo/internal/model"
	"vogo/internal/model/entity"
)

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
		if err == nil || smsprovider.DeliveryOutcomeUnknown(err) {
			t.Errorf("channel %+v: err = %v, want a definite failure", channel, err)
		}
	}
}

// smsRecordedErrorText 模拟发送记录的写入和读出：报错转成编码和参数写进 error、text_params 两列，再按查看人的语言渲染。
func smsRecordedErrorText(message i18n.Message, lang i18n.Lang) string {
	row := entity.SmsSendLog{Error: message.Key, TextParams: i18n.ParamsJSON(message.Params)}
	return smsLogErrorText(bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)}), row)
}

// 同一条发送记录的报错写进表再读出时按查看人的语言显示；服务商报错的译文由 library/sms 的测试检查。
func TestSmsRecordedErrorFollowsViewerLanguage(t *testing.T) {
	for _, test := range []struct {
		name   string
		err    error
		zh, en string
	}{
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
