package middleware

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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
	firstKeys []any
	limits    [][]int
}

func (s *stubRateStore) Do(_ context.Context, _ string, args ...any) (*gvar.Var, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, _ := args[1].(int)
	s.keyCounts = append(s.keyCounts, keys)
	s.firstKeys = append(s.firstKeys, args[2])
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
	g.Meta `path:"/job/trigger" method:"post"`
}
type rateLimitHealthReq struct {
	g.Meta `path:"/health" method:"get"`
}
type rateLimitAuthReq struct {
	g.Meta `path:"/admin/auth/identity/providers" method:"get"`
}
type rateLimitTimeoutReq struct {
	g.Meta `path:"/admin/platform/tenant/delete" method:"post"`
}
type rateLimitImportReq struct {
	g.Meta `path:"/admin/user/import" method:"post"`
}
type rateLimitFileReq struct {
	g.Meta `path:"/test/file" method:"post"`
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
		group.Bind(func(ctx context.Context, _ *rateLimitFileReq) (*rateLimitRes, error) { return handler(ctx) })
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
			group.Bind(func(ctx context.Context, _ *rateLimitImportReq) (*rateLimitRes, error) { return handler(ctx) })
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
	return rateLimitRequest(t, http.MethodGet, url, header)
}

// rateLimitRequest 按指定方法发请求；POST 带一个空 JSON 对象。
func rateLimitRequest(t *testing.T, method, url string, header http.Header) (*http.Response, JsonResponse) {
	t.Helper()
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader("{}")
	}
	request, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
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

	for _, route := range []struct{ method, path string }{{http.MethodGet, "/api/v1/admin/user/list"}, {http.MethodPost, "/api/v1/job/trigger"}} {
		response, envelope := rateLimitRequest(t, route.method, base+route.path, nil)
		if response.StatusCode != http.StatusTooManyRequests || envelope.Code != consts.CodeTooManyRequests || response.Header.Get("Retry-After") != "3" || envelope.Data != nil {
			t.Fatalf("%s: status=%d code=%d retry=%q data=%v", route.path, response.StatusCode, envelope.Code, response.Header.Get("Retry-After"), envelope.Data)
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
	const trigger = "/api/v1/job/trigger"
	for _, test := range []struct {
		method string
		path   string
		header http.Header
		keys   []int
	}{
		{http.MethodGet, "/api/v1/admin/user/list", nil, []int{2}},
		{http.MethodPost, trigger, http.Header{"Authorization": {"Bearer " + token}}, []int{2}},
		{http.MethodPost, trigger, http.Header{"Authorization": {"Bearer " + tamperToken(token)}}, []int{1}},
		{http.MethodPost, trigger + "?publicKey=" + publicKey, nil, []int{3}},
		{http.MethodPost, trigger + "?publicKey=" + tamperToken(publicKey), nil, []int{1}},
		{http.MethodPost, trigger + "?publicKey=not-a-key", nil, []int{1}},
		{http.MethodPost, trigger, http.Header{"Authorization": {"Basic abc"}}, []int{1}},
		{http.MethodGet, "/api/v1/health", nil, nil},
	} {
		before := len(store.calls())
		response, _ := rateLimitRequest(t, test.method, base+test.path, test.header)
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
func TestRequestStatementTimeoutMarksEveryRequest(t *testing.T) {
	useRateStore(t, &stubRateStore{})
	base := startRateLimitServer(t)

	_, envelope := rateLimitGet(t, base+"/api/v1/admin/user/list", nil)
	if data, _ := envelope.Data.(map[string]any); data["marked"] != true {
		t.Fatalf("an admin request must carry the statement timeout, got %v", envelope.Data)
	}
	// 删除租户只排删除前归档，归档在后台任务里做，请求不再豁免语句超时。
	request, _ := http.NewRequest(http.MethodPost, base+"/api/v1/admin/platform/tenant/delete", nil)
	_, envelope = rateLimitDo(t, request)
	if data, _ := envelope.Data.(map[string]any); data["marked"] != true {
		t.Fatalf("deleting a tenant must carry the statement timeout, got %v", envelope.Data)
	}
}

// 与运行时服务使用同一份契约，hack/contract 的回归测试核对它和实际路由一致。
func boundEndpoints(t *testing.T) []struct{ Method, Path string } {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "router", "admin-openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var result []struct{ Method, Path string }
	for path, methods := range doc.Paths {
		for method := range methods {
			result = append(result, struct{ Method, Path string }{strings.ToUpper(method), path})
		}
	}
	if len(result) == 0 {
		t.Fatal("接口契约为空")
	}
	return result
}

// 每条已绑定的 /api 路由都有限流类别；后台以外的路由必须在类别表里显式列出；类别表没有指向不存在路由的条目。
func TestEveryBoundRouteHasARateLimitClass(t *testing.T) {
	bound := map[string]bool{}
	for _, endpoint := range boundEndpoints(t) {
		bound[endpoint.Method+" "+endpoint.Path] = true
		if !strings.HasPrefix(endpoint.Path, "/api/") {
			t.Errorf("%s %s is outside /api and would bypass rate limiting", endpoint.Method, endpoint.Path)
			continue
		}
		class := ratelimit.ClassFor(endpoint.Method, endpoint.Path)
		if _, counted := ratelimit.LimitsFor(class, ratelimit.CredentialToken); !counted && class != ratelimit.ClassExempt {
			t.Errorf("%s %s resolves to class %q without limits", endpoint.Method, endpoint.Path, class)
		}
		if _, listed := ratelimit.Listed(endpoint.Method, endpoint.Path); !listed && !ratelimit.IsAdminRoute(endpoint.Path) {
			t.Errorf("%s %s must be listed in the rate limit class table", endpoint.Method, endpoint.Path)
		}
	}
	for _, key := range ratelimit.ListedRoutes() {
		// 站点文件不是接口契约里的路由，由 internal/router 的站点文件契约测试核对它们实际绑定。
		if _, route, _ := strings.Cut(key, " "); ratelimit.IsSiteFileRoute(route) {
			continue
		}
		if !bound[key] {
			t.Errorf("rate limit class table lists %s, which is not bound", key)
		}
	}
}

// 高成本写：导出创建与同步导出、导入、恢复/清除、重置密码、批量操作、任务触发、打包与文件下载，人工逐次触发，额度较低。
// 高成本只读：统计、监控、存储用量、预览、签名链接，页面加载、自动刷新和防抖预览会反复调用，额度按前端调用频率留足。
// 文件管理每次翻页都取的附件用量按普通读计数。
func TestHighCostAdminRoutesAreClassifiedByCostAndFrequency(t *testing.T) {
	for class, keys := range map[ratelimit.Class][]string{
		ratelimit.ClassAdminCostlyWrite: {
			"POST /api/v1/admin/export-task/create",
			"POST /api/v1/admin/dict-type/export",
			"POST /api/v1/admin/platform/backup/export",
			"GET /api/v1/admin/platform/backup/download",
			"POST /api/v1/admin/user/import",
			"POST /api/v1/admin/member/import",
			"POST /api/v1/admin/dict-type/import",
			"POST /api/v1/admin/platform/backup/restore",
			"POST /api/v1/admin/user/reset-password",
			"POST /api/v1/admin/member/reset-password",
			"POST /api/v1/admin/user/delete",
			"POST /api/v1/admin/user/status",
			"POST /api/v1/admin/deleted-data/restore",
			"POST /api/v1/admin/deleted-data/purge",
			"POST /api/v1/admin/identity-source/preview",
			"POST /api/v1/admin/job-center/jobs/trigger",
			"POST /api/v1/admin/cron/run",
			"GET /api/v1/admin/attachment/download",
			"POST /api/v1/admin/agent-manager/configurations/package",
		},
		ratelimit.ClassAdminCostlyRead: {
			"POST /api/v1/admin/notification-center/templates/preview",
			"POST /api/v1/admin/sms/preview",
			"POST /api/v1/admin/role/scope-preview",
			"POST /api/v1/admin/notice/publish-preview",
			"GET /api/v1/admin/notice/resend-preview",
			"POST /api/v1/admin/deleted-data/preview",
			"GET /api/v1/admin/platform/gen/preview",
			"GET /api/v1/admin/dashboard/stats",
			"GET /api/v1/admin/platform/tenant/stats",
			"GET /api/v1/admin/monitor/info",
			"GET /api/v1/admin/monitor/overview",
			"GET /api/v1/admin/monitor/hosts/trend",
			"GET /api/v1/admin/storage-config/usage",
			"GET /api/v1/admin/attachment/sign-url",
		},
		ratelimit.ClassAdminRead: {
			"GET /api/v1/admin/attachment/usage",
			"GET /api/v1/admin/attachment/chunk/progress",
		},
		ratelimit.ClassAdminBulkRead: {
			"GET /api/v1/admin/identity-source/organization-units",
			"GET /api/v1/admin/role/workspace",
		},
		ratelimit.ClassAdminUpload: {
			"POST /api/v1/admin/attachment/upload",
			"POST /api/v1/admin/attachment/chunk/merge",
			"POST /api/v1/admin/member/avatar/upload",
			"POST /api/v1/admin/user/avatar/upload",
		},
	} {
		for _, key := range keys {
			method, route, _ := strings.Cut(key, " ")
			if got := ratelimit.ClassFor(method, route); got != class {
				t.Errorf("%s must be %s, got %s", key, class, got)
			}
		}
	}
}

// readOnlyCostlyPOSTs 是高成本只读类里允许的 POST：只渲染模板、模拟编码或计算影响范围，不写数据、不对外发送。
var readOnlyCostlyPOSTs = map[string]bool{
	"POST /api/v1/admin/job-center/jobs/match-agents":          true,
	"POST /api/v1/admin/export-task/preview":                   true,
	"POST /api/v1/admin/notification-center/templates/preview": true,
	"POST /api/v1/admin/notification-center/channels/simulate": true,
	"POST /api/v1/admin/sms/preview":                           true,
	"POST /api/v1/admin/role/scope-preview":                    true,
	"POST /api/v1/admin/notice/publish-preview":                true,
	"POST /api/v1/admin/deleted-data/preview":                  true,
}

// 高成本只读的额度是高成本写的数倍，写接口不能放进这一类：这一类只允许 GET 和登记过的只读 POST。
func TestCostlyReadClassOnlyContainsReadOnlyRoutes(t *testing.T) {
	for _, key := range ratelimit.ListedRoutes() {
		method, route, _ := strings.Cut(key, " ")
		if ratelimit.ClassFor(method, route) != ratelimit.ClassAdminCostlyRead {
			continue
		}
		if method != "GET" && !readOnlyCostlyPOSTs[key] {
			t.Errorf("%s is in %s but is not a GET or a registered read-only POST", key, ratelimit.ClassAdminCostlyRead)
		}
	}
	for key := range readOnlyCostlyPOSTs {
		method, route, _ := strings.Cut(key, " ")
		if class := ratelimit.ClassFor(method, route); class != ratelimit.ClassAdminCostlyRead {
			t.Errorf("read-only POST %s is registered but classified as %s", key, class)
		}
	}
}

// multipartRoutes 从运行时接口文档（与 internal/router 绑定的路由同源生成，go test ./hack/contract 保证一致）取出接受文件上传的路由。
func multipartRoutes(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "router", "admin-openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]map[string]struct {
			RequestBody struct {
				Content map[string]any `json:"content"`
			} `json:"requestBody"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	var routes []string
	for path, operations := range document.Paths {
		for method, operation := range operations {
			if _, ok := operation.RequestBody.Content["multipart/form-data"]; ok {
				routes = append(routes, strings.ToUpper(method)+" "+path)
			}
		}
	}
	if len(routes) == 0 {
		t.Fatal("no multipart upload routes found in the runtime OpenAPI document")
	}
	return routes
}

// 上传类只放文件上传：接受 multipart 文件的后台路由必须归入上传类，或作为导入归入高成本写；分片合并按整文件上传计数。
// 大结果只读类只放 GET。
func TestUploadAndBulkReadClassesHoldOnlyTheirRoutes(t *testing.T) {
	uploads := map[string]bool{}
	for _, key := range multipartRoutes(t) {
		uploads[key] = true
		method, route, _ := strings.Cut(key, " ")
		switch class := ratelimit.ClassFor(method, route); {
		case class == ratelimit.ClassAdminUpload || class == ratelimit.ClassAdminChunk:
		case class == ratelimit.ClassAdminCostlyWrite && strings.HasSuffix(route, "/import"):
		default:
			t.Errorf("%s accepts file uploads and must be %s (or %s for imports), got %s", key, ratelimit.ClassAdminUpload, ratelimit.ClassAdminCostlyWrite, class)
		}
	}
	for _, key := range ratelimit.ListedRoutes() {
		method, route, _ := strings.Cut(key, " ")
		switch ratelimit.ClassFor(method, route) {
		case ratelimit.ClassAdminUpload, ratelimit.ClassAdminChunk:
			if !uploads[key] && route != "/api/v1/admin/attachment/chunk/merge" {
				t.Errorf("%s is in %s but does not accept a file upload", key, ratelimit.ClassAdminUpload)
			}
		case ratelimit.ClassAdminBulkRead:
			if method != "GET" {
				t.Errorf("%s is in %s but is not a GET", key, ratelimit.ClassAdminBulkRead)
			}
		}
	}
}

// costlyRouteToken 是常见的高成本接口用词。后台路由的任一路径段（按 - 拆开）出现这些词时，必须在类别表里显式归类，
// 新增的导出、导入、预览、统计、触发、下载类接口不会悄悄落进普通读写的额度。
var costlyRouteToken = regexp.MustCompile(`^(export|import|reset|batch|preview|stats|overview|trigger|run|download|sign|archive|sync|test|restore|purge|migrate|retry|simulate|send|execute|clean|clear|reconcile|stream|trend|usage|search|health|readiness|apply|upload|tree)$`)

func TestAdminRoutesThatLookCostlyAreExplicitlyClassified(t *testing.T) {
	for _, endpoint := range boundEndpoints(t) {
		if !ratelimit.IsAdminRoute(endpoint.Path) {
			continue
		}
		if _, listed := ratelimit.Listed(endpoint.Method, endpoint.Path); listed {
			continue
		}
		for _, segment := range strings.Split(strings.TrimPrefix(endpoint.Path, ratelimit.AdminRoutePrefix), "/") {
			for _, token := range strings.Split(segment, "-") {
				if costlyRouteToken.MatchString(token) {
					t.Errorf("%s %s looks high-cost (%q); classify it explicitly in the rate limit class table", endpoint.Method, endpoint.Path, token)
				}
			}
		}
	}
}

// 长连接只在建立时计一次：后台 SSE 归入长连接类；开放接口目录里的接口全部按凭据计数。
func TestLongLivedAndOpenAPIRoutesUseTheirOwnClasses(t *testing.T) {
	for _, endpoint := range boundEndpoints(t) {
		class := ratelimit.ClassFor(endpoint.Method, endpoint.Path)
		if strings.HasSuffix(endpoint.Path, "/stream") && class != ratelimit.ClassAdminStream {
			t.Errorf("%s %s streams events and must be %s, got %s", endpoint.Method, endpoint.Path, ratelimit.ClassAdminStream, class)
		}
		code := systemopenapi.OpenAPICodeForRoute(endpoint.Method, endpoint.Path)
		isOpen := class == ratelimit.ClassOpenAPI
		if (code != "") != isOpen {
			t.Errorf("%s %s: open API code %q does not match rate limit class %s", endpoint.Method, endpoint.Path, code, class)
		}
	}
}

func TestUploadAdmissionBeforeProcessing(t *testing.T) {
	store := &stubRateStore{}
	useRateStore(t, store)
	base := startRateLimitServer(t)
	post := func(path string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, base+"/api/v1/"+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "multipart/form-data; boundary=sample")
		res, _ := rateLimitDo(t, req)
		return res
	}
	if res := post("admin/user/import"); res.StatusCode != 200 {
		t.Fatalf("import: %d", res.StatusCode)
	}
	store.mu.Lock()
	got := store.limits
	store.reject = true
	store.mu.Unlock()
	if len(got) != 3 || len(got[0]) != 1 || got[0][0] != 600 || len(got[1]) != 2 || got[1][0] != 60 || len(got[2]) != 2 || got[2][0] != 30 {
		t.Fatalf("expected IP, shared scans and import limits: %v", got)
	}
	for _, path := range []string{"test/file", "admin/user/import"} {
		res := post(path)
		if res.StatusCode != 429 || res.Header.Get("Retry-After") != "3" {
			t.Fatalf("%s: %d", path, res.StatusCode)
		}
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.limits) != 5 || store.limits[3][0] != 60 || store.firstKeys[3] == store.firstKeys[4] {
		t.Fatalf("public upload gate must run before ordinary API limits: %v", store.limits)
	}
}
