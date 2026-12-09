package bizctx

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
)

func TestValuesPreferExplicitBusinessContext(t *testing.T) {
	ctx := WithValues(context.Background(), Values{
		TenantID:  "tenant-a",
		UserID:    42,
		Username:  "alice",
		TraceID:   "trace-a",
		ClientIP:  "127.0.0.1",
		UserAgent: "test-agent",
		Host:      "tenant.example.com",
	})

	if got := TenantID(ctx); got != "tenant-a" {
		t.Fatalf("TenantID() = %q", got)
	}
	if got := UserID(ctx); got != 42 {
		t.Fatalf("UserID() = %d", got)
	}
	if got := Username(ctx); got != "alice" {
		t.Fatalf("Username() = %q", got)
	}
	if got := TraceID(ctx); got != "trace-a" {
		t.Fatalf("TraceID() = %q", got)
	}
	if got := ClientIP(ctx); got != "127.0.0.1" {
		t.Fatalf("ClientIP() = %q", got)
	}
	if got := UserAgent(ctx); got != "test-agent" {
		t.Fatalf("UserAgent() = %q", got)
	}
	if got := Host(ctx); got != "tenant.example.com" {
		t.Fatalf("Host() = %q", got)
	}
}

func TestValuesAreEmptyOutsideRequestContext(t *testing.T) {
	ctx := context.Background()
	if got := Current(ctx); got != (Values{}) {
		t.Fatalf("Current() = %#v", got)
	}
}

func TestWithValuesMergesExistingBusinessContext(t *testing.T) {
	ctx := WithValues(context.Background(), Values{TraceID: "trace-a", Host: "tenant.example.com"})
	ctx = WithValues(ctx, Values{TenantID: "tenant-a", UserID: 42, Username: "alice"})
	got := Current(ctx)
	if got.TraceID != "trace-a" || got.Host != "tenant.example.com" || got.TenantID != "tenant-a" || got.UserID != 42 || got.Username != "alice" {
		t.Fatalf("business context merge lost fields: %#v", got)
	}
}

// 业务上下文只认 WithValues 写入的值，不回头读 HTTP 请求：中间件在请求上设置的租户、用户、追踪号等上下文变量，
// 没有经 WithValues 同步就读不到。服务和后台任务都依赖 bizctx，它一旦读 HTTP 请求，同一段业务代码在请求里和在定时任务、
// 队列里会从不同来源取身份；依赖方向（bizctx 不引用 ghttp）由 repocheck 检查。
func TestBusinessContextIgnoresHTTPRequestVariables(t *testing.T) {
	request := &ghttp.Request{Request: httptest.NewRequest("GET", "http://tenant.example.com/health", nil)}
	request.SetCtxVar(consts.CtxKeyTenantId, "tenant-a")
	request.SetCtxVar(consts.CtxKeyUserId, int64(42))
	request.SetCtxVar(consts.CtxKeyUsername, "alice")
	request.SetCtxVar(consts.CtxKeyTraceId, "trace-a")
	if got := Current(request.GetCtx()); got != (Values{}) {
		t.Fatalf("business context read HTTP request variables: %#v", got)
	}
}
