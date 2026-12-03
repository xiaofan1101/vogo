package observability

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"go.opentelemetry.io/otel"
)

// otlpReceiver 记录收到的 OTLP/HTTP 请求体（protobuf 里的字符串是原样字节，可以直接查找）。
type otlpReceiver struct {
	mu     sync.Mutex
	bodies [][]byte
}

func (o *otlpReceiver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil || r.URL.Path != "/v1/traces" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	o.mu.Lock()
	o.bodies = append(o.bodies, body)
	o.mu.Unlock()
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.WriteHeader(http.StatusOK)
}

func (o *otlpReceiver) received() []byte {
	o.mu.Lock()
	defer o.mu.Unlock()
	return bytes.Join(o.bodies, nil)
}

// 端到端：按配置开启链路追踪，真实的 GoFrame 请求经 OTLP/HTTP 发出，退出时发完剩余 span，发出的内容里没有敏感值。
func TestStartExportsRedactedSpansOverOTLPAndFlushesOnStop(t *testing.T) {
	receiver := &otlpReceiver{}
	collector := httptest.NewServer(receiver)
	t.Cleanup(collector.Close)
	useConfig(t, "tracing:\n  enabled: true\n  sampleRatio: 1\n  endpoint: \""+collector.URL+"/v1/traces\"\n", "")
	previousProvider, previousPropagator, previousHandler := otel.GetTracerProvider(), otel.GetTextMapPropagator(), otel.GetErrorHandler()
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
		otel.SetErrorHandler(previousHandler)
	})

	stop, err := Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	address := startTestServer(t, func(s *ghttp.Server) {
		s.BindHandler("POST:/api/v1/member/login", func(r *ghttp.Request) {
			r.SetError(gerror.New("pq: INSERT INTO member (password_hash) VALUES ('secret-sql-in-error')"))
		})
	})
	sendRequest(t, http.MethodPost, "http://"+address+"/api/v1/member/login?code=secret-oauth-code", http.Header{
		"Authorization": {"Bearer secret-jwt"},
		"Cookie":        {"session=secret-cookie"},
	})
	stop()

	body := receiver.received()
	if !bytes.Contains(body, []byte("/api/v1/member/login")) {
		t.Fatalf("Collector 没有收到请求的 span（%d 字节）", len(body))
	}
	for _, secret := range secretValues {
		if bytes.Contains(body, []byte(secret)) {
			t.Errorf("发给 Collector 的内容含有 %q", secret)
		}
	}
}
