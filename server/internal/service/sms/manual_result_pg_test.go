package sms

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
	smsprovider "vogo/internal/library/sms"
	"vogo/internal/model"
)

// unconfirmedSendError 取一个真实的「结果待确认」报错：网关收到请求后返回 503，说不清短信有没有发出。
// 出站策略从不放行本机地址，所以地址写一个放行的内网地址，只把拨号换成连本机的假网关。
func unconfirmedSendError(t *testing.T) error {
	t.Helper()
	gateway := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer gateway.Close()
	previous := http.DefaultTransport
	transport := previous.(*http.Transport).Clone()
	transport.DialTLSContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		roots := x509.NewCertPool()
		roots.AddCert(gateway.Certificate())
		dialer := tls.Dialer{Config: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
		return dialer.DialContext(ctx, "tcp", gateway.Listener.Addr().String())
	}
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = previous }()
	if err := outboundhttp.SetDeploymentAllowlist(nil, []string{"10.255.255.1/32"}); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = outboundhttp.SetDeploymentAllowlist(nil, nil) }()
	_, err := smsprovider.Send(context.Background(), smsprovider.Config{Provider: "http", Endpoint: "https://10.255.255.1/send", Token: "fixture-token"}, smsprovider.Message{}, smsTestPhone, 5*time.Second)
	if !smsprovider.DeliveryOutcomeUnknown(err) {
		t.Fatalf("a gateway answering 503 got %v, want an unconfirmed result", err)
	}
	return err
}

// 手动发送已经交给服务商之后，失败和结果待确认都作为结果返回，不当成报错：报错到了页面只剩笼统的「系统内部错误」，
// 操作人分不清短信发没发出，也不知道该不该重发。用同一个请求标识再查，得到同样的结果，不再调用服务商。
func TestManualSendReturnsTheRecordedResultPostgres(t *testing.T) {
	for _, tc := range []struct {
		name, want  string
		providerErr error
	}{
		{"accepted", "sent", nil},
		{"rejected by the provider", "failed", inputerror.Internal("sms.provider_send_failed", i18n.Params{"provider": "HTTP", "code": "REJECTED"})},
		{"no clear answer", "unknown", unconfirmedSendError(t)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newSmsSecurityFixture(t)
			enableTenantSmsChannel(t, fx.ctx, fx.tenantID)
			provider := installFakeSmsProvider(t)
			provider.err = tc.providerErr
			for range 2 {
				output, err := New().Send(fx.ctx, &model.SmsSendInput{TemplateId: fx.templateID, RequestId: "manual-request-0001", Phone: smsTestPhone, Variables: map[string]string{"name": "张三"}})
				if err != nil || output == nil || output.LogId == 0 || output.Status != tc.want {
					t.Fatalf("Send() = %+v, %v, want status %s without an error", output, err, tc.want)
				}
			}
			if provider.calls != 1 {
				t.Fatalf("the provider was called %d times, want once", provider.calls)
			}
		})
	}
}

// 还没交给服务商就被拒绝（变量不合规、渠道没配置等）仍是报错，不能返回一个发送状态。
func TestManualSendRejectedBeforeTheProviderIsAnErrorPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	if err := fx.send("manual-request-0002"); !inputerror.IsClientError(err) {
		t.Fatalf("sending without a channel got %v, want a client error", err)
	}
}
