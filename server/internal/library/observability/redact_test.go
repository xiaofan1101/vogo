package observability

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// 测试里出现的敏感值；导出的 span 里不能出现其中任何一个。
var secretValues = []string{
	"secret-jwt", "secret-cookie", "secret-set-cookie", "secret-baggage", "secret-oauth-code", "secret-fragment",
	"secret-password-hash", "secret-db-pass", "secret-session-token", "secret-client-secret", "secret-userinfo",
	"secret-sql-in-error",
}

// dumpSpans 把导出的 span 的名字、属性、事件、状态和链接拼成一个字符串，用来检查敏感值。
func dumpSpans(spans tracetest.SpanStubs) string {
	var builder strings.Builder
	for _, span := range spans {
		fmt.Fprintf(&builder, "%s|%v|%v|%v|%v\n", span.Name, span.Attributes, span.Events, span.Status, span.Links)
	}
	return builder.String()
}

func assertNoSecrets(t *testing.T, dump string) {
	t.Helper()
	for _, secret := range secretValues {
		if strings.Contains(dump, secret) {
			t.Errorf("导出的 span 含有 %q:\n%s", secret, dump)
		}
	}
}

func findSpan(t *testing.T, spans tracetest.SpanStubs, name string) tracetest.SpanStub {
	t.Helper()
	for _, span := range spans {
		if span.Name == name {
			return span
		}
	}
	t.Fatalf("没有名为 %q 的 span，实际 %s", name, dumpSpans(spans))
	return tracetest.SpanStub{}
}

func eventAttribute(span tracetest.SpanStub, event string, key attribute.Key) (string, bool) {
	for _, item := range span.Events {
		if item.Name != event {
			continue
		}
		for _, kv := range item.Attributes {
			if kv.Key == key {
				return kv.Value.String(), true
			}
		}
	}
	return "", false
}

// 按 GoFrame v2.10.4 源码里的键名构造数据库、Redis、HTTP 客户端的 span（这几类不需要真实连接）。
func TestRedactingExporterRemovesSecretsFromFrameworkSpans(t *testing.T) {
	provider, exporter := newTestTracerProvider(t, 100)
	tracer := provider.Tracer("test")
	ctx, request := tracer.Start(context.Background(), "/api/v1/member/password", trace.WithSpanKind(trace.SpanKindServer))

	_, query := tracer.Start(ctx, "Exec", trace.WithSpanKind(trace.SpanKindClient))
	query.SetAttributes(
		attribute.String("hostname", "app-1"),
		attribute.String("db.type", "pgsql"),
		attribute.String("db.statement", "UPDATE sys_user SET password_hash='$2a$10$secret-password-hash' WHERE id=1"),
		attribute.String("db.link", "pgsql:vogo_app:secret-db-pass@tcp(127.0.0.1:5432)/vogo"),
		attribute.String("db.name", "vogo"),
	)
	query.AddEvent("db.execution", trace.WithAttributes(
		attribute.String("db.execution.cost", "3 ms"),
		attribute.String("db.execution.rows", "1"),
		attribute.String("db.execution.type", "DB.ExecContext"),
	))
	query.SetStatus(codes.Error, "pq: deadlock detected, UPDATE sys_user SET password_hash='secret-sql-in-error'")
	query.End()

	_, cache := tracer.Start(ctx, "Redis.SET", trace.WithSpanKind(trace.SpanKindClient))
	cache.SetAttributes(attribute.String("redis.address", "127.0.0.1:6379"), attribute.Int("redis.db", 0))
	cache.AddEvent("redis.execution", trace.WithAttributes(
		attribute.String("redis.execution.command", "SET"),
		attribute.String("redis.execution.cost", "1 ms"),
		attribute.String("redis.execution.arguments", `["member:session:secret-session-token","1"]`),
	))
	cache.End()

	_, outbound := tracer.Start(ctx, "https://secret-userinfo:pw@api.example.com/oauth/token?client_secret=secret-client-secret#secret-fragment",
		trace.WithSpanKind(trace.SpanKindClient))
	outbound.AddEvent("http.request", trace.WithAttributes(
		attribute.String("http.request.headers", `{"Authorization":"Bearer secret-jwt"}`),
		attribute.String("http.request.baggage", `{"user":"secret-baggage"}`),
	))
	outbound.AddEvent("http.response", trace.WithAttributes(
		attribute.String("http.response.headers", `{"Set-Cookie":"sid=secret-set-cookie"}`),
	))
	outbound.End()
	request.End()

	if err := provider.ForceFlush(context.Background()); err != nil {
		t.Fatal(err)
	}
	spans := exporter.GetSpans()
	assertNoSecrets(t, dumpSpans(spans))

	exec := findSpan(t, spans, "Exec")
	if exec.Status.Code != codes.Error || exec.Status.Description != "" {
		t.Errorf("Exec status = %+v, want Error without description", exec.Status)
	}
	kept := map[attribute.Key]bool{}
	for _, kv := range exec.Attributes {
		kept[kv.Key] = true
	}
	if !kept["db.type"] || !kept["db.name"] || !kept["hostname"] || kept["db.statement"] || kept["db.link"] {
		t.Errorf("Exec attributes = %v, want db.type/db.name/hostname without db.statement/db.link", exec.Attributes)
	}
	if rows, ok := eventAttribute(exec, "db.execution", "db.execution.rows"); !ok || rows != "1" {
		t.Errorf("db.execution.rows = %q, %v; want 1", rows, ok)
	}
	if command, ok := eventAttribute(findSpan(t, spans, "Redis.SET"), "redis.execution", "redis.execution.command"); !ok || command != "SET" {
		t.Errorf("redis.execution.command = %q, %v; want SET", command, ok)
	}
	findSpan(t, spans, "/oauth/token")
}

// 真实的 GoFrame HTTP Server：请求头、Cookie、查询参数、baggage、响应头和错误详情都会写进 span。
func TestRedactingExporterRemovesSecretsFromHTTPServerSpans(t *testing.T) {
	provider, exporter := newTestTracerProvider(t, 100)
	previousProvider, previousPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(outboundTraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
	})
	address := startTestServer(t, func(s *ghttp.Server) {
		s.BindHandler("POST:/api/v1/member/login", func(r *ghttp.Request) {
			r.Response.Header().Set("Set-Cookie", "sid=secret-set-cookie")
			r.SetError(gerror.New("pq: duplicate key, INSERT INTO member (password_hash) VALUES ('secret-sql-in-error')"))
		})
	})
	header := http.Header{
		"Authorization": {"Bearer secret-jwt"},
		"Cookie":        {"session=secret-cookie"},
		"Baggage":       {"user=secret-baggage"},
		"Traceparent":   {attackerTraceParent},
	}

	sendRequest(t, http.MethodPost, "http://"+address+"/api/v1/member/login?code=secret-oauth-code", header)
	sendRequest(t, http.MethodPost, "http://"+address+"/api/v1/member/login?code=secret-oauth-code", header)

	if err := provider.ForceFlush(context.Background()); err != nil {
		t.Fatal(err)
	}
	spans := exporter.GetSpans()
	assertNoSecrets(t, dumpSpans(spans))
	var servers tracetest.SpanStubs
	for _, span := range spans {
		if span.SpanKind == trace.SpanKindServer {
			servers = append(servers, span)
		}
	}
	if len(servers) != 2 {
		t.Fatalf("server spans = %d, want 2:\n%s", len(servers), dumpSpans(spans))
	}
	for _, span := range servers {
		if span.Name != "/api/v1/member/login" {
			t.Errorf("span name = %q, want the route", span.Name)
		}
		if url, ok := eventAttribute(span, "http.request", "http.request.url"); !ok || url != "/api/v1/member/login" {
			t.Errorf("http.request.url = %q, %v; want path only", url, ok)
		}
		if span.Status.Code != codes.Error || span.Status.Description != "" {
			t.Errorf("status = %+v, want Error without description", span.Status)
		}
		if span.Parent.IsValid() || span.SpanContext.TraceID().String() == "0af7651916cd43dd8448eb211c80319c" {
			t.Errorf("入站 traceparent 成了父 span: parent=%v trace=%s", span.Parent, span.SpanContext.TraceID())
		}
	}
	if servers[0].SpanContext.TraceID() == servers[1].SpanContext.TraceID() {
		t.Error("两个请求共用了同一个 traceId，请求上下文带着启动时的 span")
	}
}

func TestPathOnly(t *testing.T) {
	for raw, want := range map[string]string{
		"/api/v1/member/login?code=1#x":       "/api/v1/member/login",
		"/api/v1/health":                      "/api/v1/health",
		"https://u:p@api.example.com/a/b?c=d": "/a/b",
		"http://api.example.com?x=1":          "/",
		"Redis.GET":                           "Redis.GET",
	} {
		if got := pathOnly(raw); got != want {
			t.Errorf("pathOnly(%q) = %q, want %q", raw, got, want)
		}
	}
}
