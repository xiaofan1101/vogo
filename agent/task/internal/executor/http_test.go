package executor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"vogo-task-agent/internal/protocol"
)

func TestHTTPHandlerRejectsPrivateAndMetadataTargets(t *testing.T) {
	handler, err := NewHTTPHandler(HTTPOptions{Timeout: time.Second, MaxResponseBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"http://127.0.0.1/admin",
		"http://10.0.0.1/internal",
		"http://169.254.169.254/latest/meta-data/",
		"file:///etc/passwd",
	} {
		payload, _ := json.Marshal(HTTPPayload{URL: target})
		result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
		if result.Error == "" {
			t.Fatalf("expected SSRF target %q to be rejected: %#v", target, result)
		}
	}
}

func TestHTTPHandlerAllowsExplicitCIDRAndCapsResponse(t *testing.T) {
	handler, err := NewHTTPHandler(HTTPOptions{
		Timeout:          time.Second,
		MaxResponseBytes: 5,
		AllowedCIDRs:     []string{"127.0.0.0/8"},
		Resolver:         net.DefaultResolver,
		RoundTripper: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader("0123456789")), Header: make(http.Header)}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(HTTPPayload{URL: "http://127.0.0.1/resource"})
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if result.Error != "" || result.Output != "01234" || !result.OutputTruncated {
		t.Fatalf("unexpected HTTP result: %#v", result)
	}
}

func TestHTTPRedirectRevalidatesTarget(t *testing.T) {
	handler, err := NewHTTPHandler(HTTPOptions{
		Timeout: time.Second, AllowedCIDRs: []string{"127.0.0.0/8"},
		RoundTripper: roundTripFunc(func(*http.Request) (*http.Response, error) {
			header := make(http.Header)
			header.Set("Location", "http://169.254.169.254/latest/meta-data")
			return &http.Response{StatusCode: http.StatusFound, Status: "302 Found", Body: io.NopCloser(strings.NewReader("")), Header: header}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(HTTPPayload{URL: "http://127.0.0.1/start"})
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if result.Error == "" {
		t.Fatalf("expected redirect SSRF rejection: %#v", result)
	}
}

// 重定向到别的主机时不带加密请求头（普通请求头照带）；同一主机内的重定向照常带上。
func TestHTTPRedirectDropsSecretHeadersAcrossOrigins(t *testing.T) {
	received := map[string]http.Header{}
	handler, err := NewHTTPHandler(HTTPOptions{
		Timeout: time.Second, AllowedCIDRs: []string{"127.0.0.0/8"},
		RoundTripper: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			received[request.URL.Host+request.URL.Path] = request.Header.Clone()
			header := make(http.Header)
			switch request.URL.Host + request.URL.Path {
			case "127.0.0.1/start":
				header.Set("Location", "http://127.0.0.1/same-host")
			case "127.0.0.1/same-host":
				header.Set("Location", "http://127.0.0.2/elsewhere")
			default:
				return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader("ok")), Header: header}, nil
			}
			return &http.Response{StatusCode: http.StatusFound, Status: "302 Found", Body: io.NopCloser(strings.NewReader("")), Header: header}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(HTTPPayload{URL: "http://127.0.0.1/start", Headers: map[string]string{"X-Api-Key": "secret-key", "X-Trace": "plain"}, SecretHeaders: []string{"X-Api-Key"}})
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if result.Error != "" {
		t.Fatalf("unexpected HTTP result: %#v", result)
	}
	if got := received["127.0.0.1/same-host"].Get("X-Api-Key"); got != "secret-key" {
		t.Fatalf("a same-host redirect must keep the secret header, got %q", got)
	}
	elsewhere := received["127.0.0.2/elsewhere"]
	if elsewhere.Get("X-Api-Key") != "" || elsewhere.Get("X-Trace") != "plain" {
		t.Fatalf("a cross-host redirect must drop only the secret header, got %v", elsewhere)
	}
}

func TestHTTPHandlerInjectsShardHeadersAndDefaultsNonShardedTasks(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		task      protocol.TaskSpec
		wantIndex string
		wantTotal string
	}{
		{name: "broadcast shard", task: protocol.TaskSpec{ShardIndex: 2, ShardTotal: 5}, wantIndex: "2", wantTotal: "5"},
		{name: "non sharded default", task: protocol.TaskSpec{}, wantIndex: "0", wantTotal: "1"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var received http.Header
			handler, err := NewHTTPHandler(HTTPOptions{
				Timeout: time.Second, AllowedCIDRs: []string{"127.0.0.0/8"},
				RoundTripper: roundTripFunc(func(request *http.Request) (*http.Response, error) {
					received = request.Header.Clone()
					return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader("ok")), Header: make(http.Header)}, nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			payload, _ := json.Marshal(HTTPPayload{URL: "http://127.0.0.1/task"})
			testCase.task.Payload = payload
			result := handler.Run(context.Background(), testCase.task, DiscardLogger{})
			if result.Error != "" || received.Get("X-Vogo-Shard-Index") != testCase.wantIndex || received.Get("X-Vogo-Shard-Total") != testCase.wantTotal {
				t.Fatalf("unexpected shard headers: index=%q total=%q result=%#v", received.Get("X-Vogo-Shard-Index"), received.Get("X-Vogo-Shard-Total"), result)
			}
		})
	}
}

func TestHTTPHandlerRejectsUserSuppliedShardHeaders(t *testing.T) {
	handler, err := NewHTTPHandler(HTTPOptions{
		Timeout: time.Second, AllowedCIDRs: []string{"127.0.0.0/8"},
		RoundTripper: roundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Fatal("reserved shard header must be rejected before transport")
			return nil, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, header := range []string{"X-Vogo-Shard-Index", "x-vogo-shard-total"} {
		payload, _ := json.Marshal(HTTPPayload{URL: "http://127.0.0.1/task", Headers: map[string]string{header: "99"}})
		result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
		if result.Error == "" {
			t.Fatalf("reserved header %q was accepted", header)
		}
	}
}

// 加密请求头的值由 Server 解密后放进 Headers 发来；对方把它原样回显到响应里时，进日志和执行结果之前要遮掉。
func TestHTTPHandlerMasksEncryptedHeaderValuesEchoedInTheResponse(t *testing.T) {
	const secret = "Bearer encrypted-token-value"
	var received http.Header
	handler, err := NewHTTPHandler(HTTPOptions{
		Timeout: time.Second, AllowedCIDRs: []string{"127.0.0.0/8"},
		RoundTripper: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			received = request.Header.Clone()
			body := "echo: " + request.Header.Get("Authorization")
			return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(HTTPPayload{
		URL: "http://127.0.0.1/task", Headers: map[string]string{"Authorization": secret}, SecretHeaders: []string{"Authorization"},
	})
	logger := &recordingLogger{}
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, logger)
	if result.Error != "" || received.Get("Authorization") != secret {
		t.Fatalf("encrypted header was not sent: header=%q result=%#v", received.Get("Authorization"), result)
	}
	if result.Output != "echo: ******" || strings.Contains(logger.String(), "encrypted-token") {
		t.Fatalf("encrypted header value leaked into output or logs: output=%q log=%q", result.Output, logger.String())
	}
}

func TestHTTPHandlerRejectsPayloadsOutsideTheContract(t *testing.T) {
	handler, err := NewHTTPHandler(HTTPOptions{
		Timeout: time.Second, AllowedCIDRs: []string{"127.0.0.0/8"},
		RoundTripper: roundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Fatal("an invalid HTTP payload must be rejected before the request is sent")
			return nil, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, payload := range map[string]string{
		"unknown field":          `{"url":"http://127.0.0.1/task","command":"id"}`,
		"secret header not sent": `{"url":"http://127.0.0.1/task","secretHeaders":["Authorization"]}`,
		"method not allowed":     `{"url":"http://127.0.0.1/task","method":"CONNECT"}`,
		"header injection":       `{"url":"http://127.0.0.1/task","headers":{"X-A":"1\r\nX-B: 2"}}`,
		"trailing data":          `{"url":"http://127.0.0.1/task"} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			result := handler.Run(context.Background(), protocol.TaskSpec{Payload: json.RawMessage(payload)}, DiscardLogger{})
			if result.Error == "" {
				t.Fatalf("payload was accepted: %#v", result)
			}
		})
	}
}

func TestHTTPConnectionErrorKeepsOriginalCauseWithoutLeakingURLQuery(t *testing.T) {
	const secret = "query-secret-must-not-leak"
	handler, err := NewHTTPHandler(HTTPOptions{
		Timeout: time.Second, AllowedCIDRs: []string{"127.0.0.0/8"},
		RoundTripper: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("upstream connection refused")
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(HTTPPayload{URL: "http://127.0.0.1/task?token=" + secret})
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if !strings.Contains(result.Error, "upstream connection refused") {
		t.Fatalf("original third-party error cause was lost: %#v", result)
	}
	if strings.Contains(result.Error, secret) {
		t.Fatalf("task URL query leaked through third-party error: %#v", result)
	}
}

func TestRegistryHotConfigurationReplacesHTTPCIDRAndResponseLimit(t *testing.T) {
	registry, err := NewRegistry(RegistryOptions{
		Enabled: []string{"http"},
		HTTP: HTTPOptions{
			Timeout: time.Second, MaxResponseBytes: 10,
			RoundTripper: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader("0123456789")), Header: make(http.Header)}, nil
			}),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	handler, _ := registry.Get("http")
	payload, _ := json.Marshal(HTTPPayload{URL: "http://127.0.0.1/task"})
	if result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{}); result.Error == "" {
		t.Fatal("packaged private-network denial was not active")
	}
	timeout := 500 * time.Millisecond
	responseBytes := int64(5)
	allowed := []string{"127.0.0.0/8"}
	if err = registry.Reconfigure(RemoteConfiguration{HTTP: &RemoteHTTPConfiguration{
		Timeout: &timeout, MaxResponseBytes: &responseBytes, AllowedCIDRs: &allowed,
	}}); err != nil {
		t.Fatal(err)
	}
	handler, _ = registry.Get("http")
	result := handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	if result.Error != "" || result.Output != "01234" || !result.OutputTruncated {
		t.Fatalf("hot HTTP CIDR/response limit was not applied: %#v", result)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// 修复前只靠 Go 的 IsPrivate 等判断，NAT64（64:ff9b::/96）、6to4、Teredo 这类把 IPv4 嵌进 IPv6 的地址被当成公网放行：
// 在开了 NAT64 的网络里，64:ff9b::a00:5 实际连到 10.0.0.5。这些地址任何 allowedCidrs 都不能放开。
func TestHTTPHandlerNeverAllowsAddressTranslationRanges(t *testing.T) {
	for _, allowed := range [][]string{nil, {"0.0.0.0/0", "::/0"}} {
		handler, err := NewHTTPHandler(HTTPOptions{Timeout: time.Second, MaxResponseBytes: 1024, AllowedCIDRs: allowed})
		if err != nil {
			t.Fatal(err)
		}
		typed := handler.(*httpHandler)
		for _, target := range []string{"64:ff9b::a00:5", "64:ff9b:1::a00:5", "2002:a00:5::1", "2001:0:4136:e378::1", "100::1", "0.1.2.3", "240.0.0.1", "::"} {
			if err := typed.validateIP(net.ParseIP(target)); err == nil {
				t.Errorf("allowed=%v accepted the translation or reserved address %s", allowed, target)
			}
		}
	}
}
