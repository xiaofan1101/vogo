package sms

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

func resolvedClient(t *testing.T, address string, lookupErr error) *http.Client {
	t.Helper()
	policy, err := outboundhttp.NewPolicyWithResolver(nil, nil, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP(address)}}, lookupErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return outboundhttp.NewClient(policy, time.Second)
}

// 请求没有发出时短信一定没有发出，记成失败；三个服务商的判断一致。
func TestProvidersReportUnsentRequestsAsFailed(t *testing.T) {
	message := Message{RequestID: "sys:notification:1:1", TemplateCode: "notice", ProviderTemplateID: "SMS_1", Signature: "签名", Content: "内容"}
	senders := map[string]func(*http.Client) error{
		ProviderHTTP: func(client *http.Client) error {
			_, err := sendSMSHTTPRequest(context.Background(), client, message, "13800000000", "https://gateway.example/send", "token")
			return err
		},
		ProviderAliyun: func(client *http.Client) error {
			_, err := sendAliyunSMSRequest(context.Background(), client, "https://sms.example/", "id", "secret", message, "13800000000")
			return err
		},
		ProviderTencent: func(client *http.Client) error {
			_, err := sendTencentSMSRequest(context.Background(), client, "https://sms.example/", Config{AccessKeyID: "id", AccessKeySecret: "secret", SdkAppID: "1", Region: "ap-guangzhou"}, message, "13800000000")
			return err
		},
	}
	failures := map[string]struct {
		client    *http.Client
		key       string
		temporary bool
	}{
		"域名解析失败":  {resolvedClient(t, "", errors.New("no such host")), "sms.provider_unreachable", true},
		"被出站策略拦下": {resolvedClient(t, "10.0.0.1", nil), "sms.endpoint_unsafe", false},
	}
	for provider, send := range senders {
		for name, failure := range failures {
			t.Run(provider+"/"+name, func(t *testing.T) {
				err := send(failure.client)
				if err == nil || DeliveryOutcomeUnknown(err) {
					t.Fatalf("an SMS request that never left must fail definitely: %v", err)
				}
				if DeliveryTemporary(err) != failure.temporary {
					t.Fatalf("temporary = %v: %v", DeliveryTemporary(err), err)
				}
				if message, ok := inputerror.Message(err); !ok || message.Key != failure.key {
					t.Fatalf("reason = %#v, want %s", message, failure.key)
				}
			})
		}
	}
}

// 服务商明确说太频繁时短信没有发出，过一会儿可以再发；其他拒绝不能重发。
func TestProvidersReportThrottlingAsTemporary(t *testing.T) {
	aliyun := func(status int, body string) error {
		_, err := parseAliyunSendSmsResponse(status, []byte(body))
		return err
	}
	tencent := func(status int, body string) error {
		_, err := parseTencentSendSmsResponse(status, []byte(body))
		return err
	}
	for name, test := range map[string]struct {
		err       error
		temporary bool
	}{
		"HTTP 网关 429": {smsSendFailedHTTP(smsProviderNameHTTP, http.StatusTooManyRequests), true},
		"HTTP 网关 400": {smsSendFailedHTTP(smsProviderNameHTTP, http.StatusBadRequest), false},
		"阿里云接口限流":     {aliyun(400, `{"Code":"Throttling.User"}`), true},
		"阿里云 429":     {aliyun(429, `{}`), true},
		"阿里云号码限额":     {aliyun(200, `{"Code":"isv.BUSINESS_LIMIT_CONTROL"}`), false},
		"腾讯云接口限流":     {tencent(200, `{"Response":{"Error":{"Code":"RequestLimitExceeded"}}}`), true},
		"腾讯云号码限额":     {tencent(200, `{"Response":{"SendStatusSet":[{"Code":"LimitExceeded.PhoneNumberDailyLimit"}]}}`), false},
	} {
		if test.err == nil || DeliveryOutcomeUnknown(test.err) || DeliveryTemporary(test.err) != test.temporary {
			t.Errorf("%s: temporary = %v, want %v (%v)", name, DeliveryTemporary(test.err), test.temporary, test.err)
		}
	}
}
