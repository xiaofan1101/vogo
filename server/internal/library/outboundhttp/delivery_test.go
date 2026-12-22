package outboundhttp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection reset")
}

func resolvedPolicy(t *testing.T, address string, lookupErr error) Policy {
	t.Helper()
	policy, err := NewPolicyWithResolver(nil, nil, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP(address)}}, lookupErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

// localClient 按真实客户端的结构组装，只把拨号换成连本机的测试服务：出站策略不放行本机地址。
func localClient(t *testing.T, transport *http.Transport, timeout time.Duration) *http.Client {
	t.Helper()
	return &http.Client{Transport: safeRoundTripper{policy: resolvedPolicy(t, "8.8.8.8", nil), next: transport}, Timeout: timeout}
}

func dialTo(address string) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, address)
	}
}

func postOnce(t *testing.T, client *http.Client, address string) error {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, address, strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	response, err := Do(client, request)
	if err == nil {
		_ = response.Body.Close()
	}
	return err
}

func closedPort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

// dropAfterRequest 收下请求后直接断开，不给响应。
func dropAfterRequest(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

func TestDoReportsRequestsThatWereNeverSent(t *testing.T) {
	untrusted := httptest.NewTLSServer(http.HandlerFunc(dropAfterRequest))
	defer untrusted.Close()
	stalled := func(ctx context.Context, _, _ string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	cases := map[string]struct {
		client             *http.Client
		blocked, retryable bool
	}{
		"域名解析失败":   {NewClient(resolvedPolicy(t, "", errors.New("no such host")), time.Second), false, true},
		"被出站策略拦下":  {NewClient(resolvedPolicy(t, "10.0.0.1", nil), time.Second), true, false},
		"连接被拒绝":    {localClient(t, &http.Transport{DialContext: dialTo(closedPort(t))}, time.Second), false, true},
		"连接超时":     {localClient(t, &http.Transport{DialContext: stalled}, 50*time.Millisecond), false, true},
		"对方证书不受信任": {localClient(t, &http.Transport{DialContext: dialTo(untrusted.Listener.Addr().String())}, time.Second), false, false},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			err := postOnce(t, test.client, "https://receiver.example/hook")
			if !IsNotSent(err) {
				t.Fatalf("a request that never left must be reported as not sent: %v", err)
			}
			if IsBlocked(err) != test.blocked || IsRetryable(err) != test.retryable {
				t.Fatalf("blocked=%v retryable=%v: %v", IsBlocked(err), IsRetryable(err), err)
			}
		})
	}
}

func TestDoKeepsSentRequestsUnconfirmed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(dropAfterRequest))
	defer server.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// 读完请求体，服务端才能发现客户端断开。
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	defer slow.Close()
	http2 := httptest.NewUnstartedServer(http.HandlerFunc(dropAfterRequest))
	http2.EnableHTTP2 = true
	http2.StartTLS()
	defer http2.Close()
	http2Transport := http2.Client().Transport.(*http.Transport).Clone()
	http2Transport.DialContext = dialTo(http2.Listener.Addr().String())
	http2Transport.TLSClientConfig.ServerName = "example.com"
	// 第一次请求已经被处理，重定向的目标连不上：不能说请求没有发出。
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://second.example/", http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	refused := closedPort(t)
	redirectTransport := &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		if strings.HasPrefix(address, "second.example") {
			return dialTo(refused)(ctx, network, address)
		}
		return dialTo(redirect.Listener.Addr().String())(ctx, network, address)
	}}
	cases := map[string]struct {
		client  *http.Client
		address string
	}{
		"收到请求后断开":        {localClient(t, &http.Transport{DialContext: dialTo(server.Listener.Addr().String())}, time.Second), "http://receiver.example/"},
		"HTTP/2 收到请求后断开": {localClient(t, http2Transport, time.Second), "https://receiver.example/"},
		"等响应超时":          {localClient(t, &http.Transport{DialContext: dialTo(slow.Listener.Addr().String())}, 100*time.Millisecond), "http://receiver.example/"},
		"重定向的目标连不上":      {localClient(t, redirectTransport, time.Second), "http://receiver.example/"},
		"看不出有没有发出":       {&http.Client{Transport: failingTransport{}}, "http://receiver.example/"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			if err := postOnce(t, test.client, test.address); err == nil || IsNotSent(err) || IsRetryable(err) {
				t.Fatalf("the receiver may have processed this request, got %v", err)
			}
		})
	}
}
