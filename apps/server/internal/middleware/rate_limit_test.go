package middleware

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	"vogo/internal/security/ratelimit"
	"vogo/internal/tenancy"
)

// stubRateStore 记录每次计数检查的键数量，按设定返回放行或拒绝。
type stubRateStore struct {
	mu        sync.Mutex
	reject    bool
	keyCounts []int
}

func (s *stubRateStore) Do(_ context.Context, _ string, args ...any) (*gvar.Var, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, _ := args[1].(int)
	s.keyCounts = append(s.keyCounts, keys)
	if s.reject {
		return gvar.New([]any{1, 2500}), nil
	}
	return gvar.New([]any{0, 0}), nil
}

func (s *stubRateStore) calls() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int(nil), s.keyCounts...)
}

func useRateStore(t *testing.T, store *stubRateStore) {
	t.Helper()
	previous := rateLimiter
	rateLimiter = ratelimit.NewLimiter(func() (ratelimit.Store, error) { return store, nil })
	t.Cleanup(func() { rateLimiter = previous })
}

type rateLimitAdminReq struct {
	g.Meta `path:"/admin/user/list" method:"get"`
}
type rateLimitOpenReq struct {
	g.Meta `path:"/configs/{appId}/{cluster}/{namespace}" method:"get"`
}
type rateLimitHealthReq struct {
	g.Meta `path:"/health" method:"get"`
}
type rateLimitAuthReq struct {
	g.Meta `path:"/admin/auth/identity/providers" method:"get"`
}
type rateLimitTimeoutReq struct {
	g.Meta `path:"/admin/platform/backup/restore" method:"post"`
}
type rateLimitRes struct {
	Marked bool `json:"marked"`
}

// startRateLimitServer 按 cmd.go 的顺序挂上全局限流和后台限流；后台组用固定的租户和账号代替真实认证。
func startRateLimitServer(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.Use(ResponseHandler)
	server.Use(RequestStatementTimeout)
	server.Use(PublicRateLimit)
	handler := func(ctx context.Context) (*rateLimitRes, error) {
		return &rateLimitRes{Marked: statementTimeoutMarked(ctx)}, nil
	}
	server.Group("/api/v1", func(group *ghttp.RouterGroup) {
		group.Bind(func(ctx context.Context, _ *rateLimitOpenReq) (*rateLimitRes, error) { return handler(ctx) })
		group.Bind(func(ctx context.Context, _ *rateLimitHealthReq) (*rateLimitRes, error) { return handler(ctx) })
		group.Bind(func(ctx context.Context, _ *rateLimitAuthReq) (*rateLimitRes, error) { return handler(ctx) })
		group.Group("/", func(group *ghttp.RouterGroup) {
			group.Middleware(func(r *ghttp.Request) {
				r.SetCtxVar(consts.CtxKeyTenantId, "tenant_a")
				r.SetCtxVar(consts.CtxKeyUserId, int64(42))
				r.Middleware.Next()
			})
			group.Middleware(AdminRateLimit)
			group.Bind(func(ctx context.Context, _ *rateLimitAdminReq) (*rateLimitRes, error) { return handler(ctx) })
			group.Bind(func(ctx context.Context, _ *rateLimitTimeoutReq) (*rateLimitRes, error) { return handler(ctx) })
		})
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return "http://" + listener.Addr().String()
}

// statementTimeoutMarked 判断上下文是否带有请求语句超时标记。
func statementTimeoutMarked(ctx context.Context) bool {
	timeout, ok := tenancy.StatementTimeout(ctx)
	return ok && timeout == tenancy.RequestStatementTimeout
}

func rateLimitGet(t *testing.T, url string, header http.Header) (*http.Response, JsonResponse) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, values := range header {
		request.Header[key] = values
	}
	return rateLimitDo(t, request)
}

func rateLimitDo(t *testing.T, request *http.Request) (*http.Response, JsonResponse) {
	t.Helper()
	response, err := (&http.Client{Timeout: 3 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var envelope JsonResponse
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return response, envelope
}

// 超过限额的请求返回 429、统一错误码和 Retry-After，不进入处理函数。
func TestRateLimitRejectsWithTooManyRequests(t *testing.T) {
	store := &stubRateStore{reject: true}
	useRateStore(t, store)
	base := startRateLimitServer(t)

	for _, path := range []string{"/api/v1/admin/user/list", "/api/v1/configs/app/default/application"} {
		response, envelope := rateLimitGet(t, base+path, nil)
		if response.StatusCode != http.StatusTooManyRequests || envelope.Code != consts.CodeTooManyRequests || response.Header.Get("Retry-After") != "3" || envelope.Data != nil {
			t.Fatalf("%s: status=%d code=%d retry=%q data=%v", path, response.StatusCode, envelope.Code, response.Header.Get("Retry-After"), envelope.Data)
		}
	}
}

// 后台按“租户 + 账号”和“租户”两级计数（只由后台中间件计一次）；开放接口先检查 IP 桶的鉴权失败次数，再按凭据格式决定是否计凭据
// （publicKey 另按“凭据 + IP 桶”计数）；
// 健康检查不计数。
func TestRateLimitCountsTheExpectedSubjects(t *testing.T) {
	store := &stubRateStore{}
	useRateStore(t, store)
	base := startRateLimitServer(t)

	token := "Bearer vogo_api_" + strings.Repeat("a", 32) + "_" + strings.Repeat("b", 64)
	for _, test := range []struct {
		path   string
		header http.Header
		keys   []int
	}{
		{"/api/v1/admin/user/list", nil, []int{2}},
		{"/api/v1/configs/app/default/application", http.Header{"Authorization": {token}}, []int{3}},
		{"/api/v1/configs/app/default/application?publicKey=pub_" + strings.Repeat("c", 32), nil, []int{4}},
		{"/api/v1/configs/app/default/application?publicKey=not-a-key", nil, []int{2}},
		{"/api/v1/configs/app/default/application", http.Header{"Authorization": {"Basic abc"}}, []int{2}},
		{"/api/v1/health", nil, nil},
	} {
		before := len(store.calls())
		response, _ := rateLimitGet(t, base+test.path, test.header)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s: status %d", test.path, response.StatusCode)
		}
		got := store.calls()[before:]
		if len(got) != len(test.keys) || (len(got) == 1 && got[0] != test.keys[0]) {
			t.Fatalf("%s: counted keys %v, want %v", test.path, got, test.keys)
		}
	}
}

// 限流按实际匹配到的路由（方法 + 模板）归类，而不是请求方法：GoFrame 按 Access-Control-Request-Method 为 OPTIONS 选路由，
// 后台未登录认证入口无论用什么方法到达，都计入 admin.auth 的每 IP 计数（1 个键）。
func TestRateLimitClassifiesByTheMatchedRouteMethod(t *testing.T) {
	store := &stubRateStore{}
	useRateStore(t, store)
	base := startRateLimitServer(t)

	for _, method := range []string{http.MethodGet, http.MethodOptions} {
		request, _ := http.NewRequest(method, base+"/api/v1/admin/auth/identity/providers", nil)
		request.Header.Set("Access-Control-Request-Method", http.MethodGet)
		before := len(store.calls())
		response, err := (&http.Client{Timeout: 3 * time.Second}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if got := store.calls()[before:]; len(got) != 1 || got[0] != 1 {
			t.Fatalf("%s /admin/auth/identity/providers: counted keys %v, want one admin.auth IP key", method, got)
		}
	}
}

// HTTP 请求的上下文带有语句超时标记，豁免的平台维护接口不带。
func TestRequestStatementTimeoutMarksRequestsExceptExemptRoutes(t *testing.T) {
	useRateStore(t, &stubRateStore{})
	base := startRateLimitServer(t)

	_, envelope := rateLimitGet(t, base+"/api/v1/admin/user/list", nil)
	if data, _ := envelope.Data.(map[string]any); data["marked"] != true {
		t.Fatalf("an admin request must carry the statement timeout, got %v", envelope.Data)
	}
	request, _ := http.NewRequest(http.MethodPost, base+"/api/v1/admin/platform/backup/restore", nil)
	_, envelope = rateLimitDo(t, request)
	if data, _ := envelope.Data.(map[string]any); data["marked"] != false {
		t.Fatalf("an exempt maintenance route must not carry the statement timeout, got %v", envelope.Data)
	}
}
