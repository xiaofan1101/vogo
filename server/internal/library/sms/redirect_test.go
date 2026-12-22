package sms

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"vogo/internal/library/inputerror"
)

// redirectingProvider 模拟要求跳转的服务商：第一个地址回 status，跳转后的地址回 accepted（发送成功）并计数。
type redirectingProvider struct {
	status   int
	accepted string
	followed int
}

func (p *redirectingProvider) RoundTrip(request *http.Request) (*http.Response, error) {
	status, header, body := p.status, http.Header{"Location": {"https://final.example/"}}, ""
	if request.URL.Host == "final.example" {
		p.followed++
		status, header, body = http.StatusOK, http.Header{}, p.accepted
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body)), Request: request}, nil
}

// 服务商要求跳转时短信没有发出：不跟随，记为明确失败，不能因为跳转后的地址回了成功就记成已发送。
func TestProvidersDoNotFollowRedirects(t *testing.T) {
	message := Message{RequestID: "sys:notification:1:1", TemplateCode: "notice", ProviderTemplateID: "SMS_1", Signature: "签名", Content: "内容"}
	for provider, test := range map[string]struct {
		accepted string
		send     func(*http.Client) (string, error)
	}{
		ProviderHTTP: {`{"messageId":"1"}`, func(client *http.Client) (string, error) {
			return sendSMSHTTPRequest(context.Background(), client, message, "13800000000", "https://gateway.example/send", "token")
		}},
		ProviderAliyun: {`{"Code":"OK","BizId":"1"}`, func(client *http.Client) (string, error) {
			return sendAliyunSMSRequest(context.Background(), client, "https://sms.example/", "id", "secret", message, "13800000000")
		}},
		ProviderTencent: {`{"Response":{"SendStatusSet":[{"Code":"Ok","SerialNo":"1"}]}}`, func(client *http.Client) (string, error) {
			return sendTencentSMSRequest(context.Background(), client, "https://sms.example/", Config{AccessKeyID: "id", AccessKeySecret: "secret", SdkAppID: "1", Region: "ap-guangzhou"}, message, "13800000000")
		}},
	} {
		for _, status := range []int{301, 302, 303, 307, 308} {
			t.Run(fmt.Sprintf("%s/%d", provider, status), func(t *testing.T) {
				server := &redirectingProvider{status: status, accepted: test.accepted}
				id, err := test.send(&http.Client{Transport: server})
				if server.followed != 0 || id != "" {
					t.Fatalf("the redirect target received %d requests, message id %q", server.followed, id)
				}
				if DeliveryOutcomeUnknown(err) || DeliveryTemporary(err) {
					t.Fatalf("a redirect must be a definite failure: %v", err)
				}
				if reason, _ := inputerror.Message(err); reason.Key != "sms.provider_redirected" || reason.Params["status"] != status {
					t.Fatalf("reason = %#v (%v)", reason, err)
				}
			})
		}
	}
}
