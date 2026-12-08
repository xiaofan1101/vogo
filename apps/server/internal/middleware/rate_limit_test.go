package middleware

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	"vogo/internal/library/ratelimit"
	"vogo/internal/library/tenancy"
	systemopenapi "vogo/internal/service/system/openapi"
)

// stubRateStore 记录每次计数检查的键数量和各键的上限，按设定返回放行或拒绝。
type stubRateStore struct {
	mu        sync.Mutex
	reject    bool
	keyCounts []int
	limits    [][]int
}

func (s *stubRateStore) Do(_ context.Context, _ string, args ...any) (*gvar.Var, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, _ := args[1].(int)
	s.keyCounts = append(s.keyCounts, keys)
	// EVAL 参数：脚本、键数、各键、窗口毫秒、各键上限、各键是否计数。
	limits := make([]int, 0, keys)
	for _, limit := range args[3+keys : 3+2*keys] {
		value, _ := limit.(int)
		limits = append(limits, value)
	}
	s.limits = append(s.limits, limits)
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

// useRateStore 让限流计数使用桩 Redis，租户倍率按默认值（不查库）。
func useRateStore(t *testing.T, store *stubRateStore) {
	t.Helper()
	previous, previousScale := rateLimiter, rateLimitTenantScale
	rateLimiter = ratelimit.NewLimiter(func() (ratelimit.Store, error) { return store, nil })
	rateLimitTenantScale = func(context.Context, string) int { return ratelimit.DefaultTenantScale }
	t.Cleanup(func() { rateLimiter, rateLimitTenantScale = previous, previousScale })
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

// startRateLimitServer 按 internal/router 的顺序挂上全局限流和后台限流；后台组用固定的租户和账号代替真实认证。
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
	// 站点根路径下的站点文件和门户入口页按 internal/router 的方式直接绑定处理器。
	for _, path := range []string{"/robots.txt", "/sitemap.xml", "/"} {
		server.BindHandler("GET:"+path, func(r *ghttp.Request) { r.Response.Write("site file") })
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

// 后台按“租户 + 账号”和“租户”两级计数（只由后台中间件计一次）；开放接口按凭据验签结果决定是否计凭据
// （publicKey 另按“凭据 + IP 桶”计数），伪造或改动过的凭据只计 IP 桶；测试服务从 IPv4 回环地址访问，网络桶就是 IP 桶，
// 不另外计数；健康检查不计数。
func TestRateLimitCountsTheExpectedSubjects(t *testing.T) {
	store := &stubRateStore{}
	useRateStore(t, store)
	base := startRateLimitServer(t)

	token, _, _, err := systemopenapi.NewManagedAPIToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := systemopenapi.NewManagedAPIPublicKey(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path   string
		header http.Header
		keys   []int
	}{
		{"/api/v1/admin/user/list", nil, []int{2}},
		{"/api/v1/configs/app/default/application", http.Header{"Authorization": {"Bearer " + token}}, []int{2}},
		{"/api/v1/configs/app/default/application", http.Header{"Authorization": {"Bearer " + tamperToken(token)}}, []int{1}},
		{"/api/v1/configs/app/default/application?publicKey=" + publicKey, nil, []int{3}},
		{"/api/v1/configs/app/default/application?publicKey=" + tamperToken(publicKey), nil, []int{1}},
		{"/api/v1/configs/app/default/application?publicKey=not-a-key", nil, []int{1}},
		{"/api/v1/configs/app/default/application", http.Header{"Authorization": {"Basic abc"}}, []int{1}},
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

// 后台租户额度按租户倍率缩放：中间件按认证出的租户查倍率，账号额度不变，租户额度 = 默认倍率下的额度 × 倍率 / 默认倍率。
// robots.txt、sitemap.xml 不在 /api 下，但要解析租户、查询公开内容，同样按 portal 只计来源 IP 桶一个键，超限返回 429；
// 门户入口页等其他根路径路由不计数。
func TestRateLimitCountsSiteFilesOutsideAPI(t *testing.T) {
	store := &stubRateStore{}
	useRateStore(t, store)
	base := startRateLimitServer(t)
	client := http.Client{Timeout: 3 * time.Second}
	for path, keys := range map[string][]int{"/robots.txt": {1}, "/sitemap.xml": {1}, "/": nil} {
		before := len(store.calls())
		response, err := client.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s: status %d", path, response.StatusCode)
		}
		if got := store.calls()[before:]; len(got) != len(keys) || (len(got) == 1 && got[0] != keys[0]) {
			t.Fatalf("%s: counted keys %v, want %v", path, got, keys)
		}
	}
	store.mu.Lock()
	store.reject = true
	store.mu.Unlock()
	response, err := client.Get(base + "/sitemap.xml")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusTooManyRequests || response.Header.Get("Retry-After") == "" {
		t.Fatalf("rejected sitemap: status=%d retry=%q", response.StatusCode, response.Header.Get("Retry-After"))
	}
}

func TestAdminRateLimitScalesTheTenantLimitByTheTenantScale(t *testing.T) {
	store := &stubRateStore{}
	useRateStore(t, store)
	const scale = 50
	var lookedUp []string
	rateLimitTenantScale = func(_ context.Context, tenantID string) int {
		lookedUp = append(lookedUp, tenantID)
		return scale
	}
	base := startRateLimitServer(t)

	if response, _ := rateLimitGet(t, base+"/api/v1/admin/user/list", nil); response.StatusCode != http.StatusOK {
		t.Fatalf("status %d", response.StatusCode)
	}
	limits, _ := ratelimit.LimitsFor(ratelimit.ClassAdminRead, ratelimit.CredentialNone)
	got := store.limits
	if len(lookedUp) != 1 || lookedUp[0] != "tenant_a" {
		t.Fatalf("the tenant scale must be looked up for the authenticated tenant, got %v", lookedUp)
	}
	want := []int{limits.PerUser, ratelimit.TenantLimit(limits, scale)}
	if len(got) != 1 || len(got[0]) != 2 || got[0][0] != want[0] || got[0][1] != want[1] || want[1] != limits.PerUser*scale {
		t.Fatalf("admin limits %v, want account %d and tenant %d", got, want[0], want[1])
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
