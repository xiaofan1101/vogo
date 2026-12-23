package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/ratelimit"
	"vogo/internal/model"
	systemopenapi "vogo/internal/service/system/openapi"
)

// 调用日志记的状态要和调用方收到的一致：参数校验不通过回 400，不能记成 500。
func TestOpenAPICallStatusMatchesTheResponse(t *testing.T) {
	request := &ghttp.Request{Request: httptest.NewRequest(http.MethodPost, "/api/v1/job/trigger", nil)}
	for name, tc := range map[string]struct {
		err  error
		want int
	}{
		"validation": {gerror.NewCode(gcode.CodeValidationFailed, "job.request_id_required"), http.StatusBadRequest},
		"limited":    {inputerror.New(consts.CodeTooManyRequests, "access.too_many_requests"), http.StatusTooManyRequests},
		"forbidden":  {inputerror.New(consts.CodeNoPermission, "access.open_api_forbidden"), http.StatusForbidden},
		"internal":   {errors.New("connection refused"), http.StatusInternalServerError},
	} {
		if got := openAPICallStatus(request, tc.err); got != tc.want {
			t.Errorf("%s: status=%d, want %d", name, got, tc.want)
		}
	}
}

func TestManagedAPIBoundaryDeniesUndeclaredAndAnonymousRoutes(t *testing.T) {
	// 门禁拒绝凭据时会记一次鉴权失败；换成桩计数，不写共享 Redis。
	useRateStore(t, &stubRateStore{})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.Use(CORS, ResponseHandler, OpenAPIGuard)
	called := false
	for _, route := range []string{"GET:/api/v1/unregistered", "GET:/api/v2/new-api", "POST:/api/v1/job/trigger"} {
		server.BindHandler(route, func(r *ghttp.Request) { called = true; r.Response.Write("must not execute") })
	}
	server.BindHandler("GET:/api/v1/health", func(r *ghttp.Request) { r.Response.Write("healthy") })
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	base := "http://" + listener.Addr().String()
	client := http.Client{Timeout: time.Second * 3}
	for _, route := range []struct{ method, path string }{{"GET", "/api/v1/unregistered"}, {"GET", "/api/v2/new-api"}, {"POST", "/api/v1/job/trigger"}} {
		path := route.path
		req, _ := http.NewRequest(route.method, base+path, nil)
		req.Header.Set("Cookie", "admin_token=not-an-api-token")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("%s status=%d", path, res.StatusCode)
		}
	}
	if called {
		t.Fatal("denied request executed handler")
	}
	res, err := client.Get(base + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal("first-party health endpoint blocked")
	}
	req, _ := http.NewRequest("OPTIONS", base+"/api/v1/job/trigger", nil)
	req.Header.Set("Origin", "https://external.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 204 || res.Header.Get("Access-Control-Allow-Origin") != "*" || res.Header.Get("Access-Control-Allow-Credentials") == "true" {
		t.Fatal("managed API preflight must allow explicit token callers without ambient credentials")
	}
}

// startOpenAPIGateServer 按 internal/router 的顺序挂上全局限流和开放接口门禁，门禁的凭据校验见 authorizeManagedOpenAPI。
func startOpenAPIGateServer(t *testing.T) string {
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
	server.Use(ResponseHandler, PublicRateLimit, OpenAPIGuard)
	server.Group("/api/v1", func(group *ghttp.RouterGroup) {
		group.Bind(func(context.Context, *rateLimitOpenReq) (*rateLimitRes, error) { return &rateLimitRes{}, nil })
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return "http://" + listener.Addr().String()
}

// forgedOpenAPIRequests 是攻击者在同一来源刷出的伪造凭据请求数，超过修复前来源鉴权失败的拦截上限（每分钟 60 次）。
const forgedOpenAPIRequests = 100

// 修复前同一来源一分钟内鉴权失败达到上限后，该来源的开放接口请求一律返回 429：攻击者与合法调用方共用出口
// （IPv4 NAT、同一 /48）时，刷几十次假 Token 就能挡住同一出口还没调用过的合法凭据。伪造的凭据现在验签失败，
// 只计入该 IP “没有有效凭据”的额度，持有有效凭据的调用方不受影响。
func TestForgedOpenAPICredentialsDoNotBlockValidCallersOnTheSameSource(t *testing.T) {
	previousLimiter, previousAuthorize := rateLimiter, authorizeManagedOpenAPI
	t.Cleanup(func() { rateLimiter, authorizeManagedOpenAPI = previousLimiter, previousAuthorize })
	// Redis 不可用时限流退回本进程计数，语义与 Redis 计数相同；测试不依赖也不污染共享 Redis。
	rateLimiter = ratelimit.NewLimiter(func() (ratelimit.Store, error) { return nil, errors.New("redis is not used in this test") })
	newToken := func() string {
		token, _, _, err := systemopenapi.NewManagedAPIToken(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	inUse, firstCall := newToken(), newToken()
	authorizeManagedOpenAPI = func(_ context.Context, code, token, _ string) (model.OpenAPIAccess, error) {
		if token == inUse || token == firstCall {
			return model.OpenAPIAccess{Code: code, TenantId: consts.DefaultTenantId, TokenId: 1, Key: "key"}, nil
		}
		return model.OpenAPIAccess{}, gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "API 未开放或当前调用未获授权")
	}
	base := startOpenAPIGateServer(t)
	path := base + "/api/v1/job/trigger"
	bearer := func(token string) http.Header { return http.Header{"Authorization": {"Bearer " + token}} }
	expectServed := func(step, token string) {
		t.Helper()
		response, envelope := rateLimitRequest(t, http.MethodPost, path, bearer(token))
		if response.StatusCode != http.StatusOK || envelope.Code != consts.CodeSuccess {
			t.Fatalf("%s: status=%d code=%d, want the request served", step, response.StatusCode, envelope.Code)
		}
	}

	expectServed("credential in use before the attack", inUse)
	for i := range forgedOpenAPIRequests {
		response, envelope := rateLimitRequest(t, http.MethodPost, path, bearer(tamperToken(newToken())))
		if envelope.Code != consts.CodeNoPermission && envelope.Code != consts.CodeTooManyRequests {
			t.Fatalf("forged credential %d must be denied or throttled, status=%d code=%d", i, response.StatusCode, envelope.Code)
		}
	}
	expectServed("credential in use during the attack", inUse)
	expectServed("credential calling for the first time during the attack", firstCall)
}

// tamperToken 改动 Token 的最后一个字符，格式保持合法。
func tamperToken(token string) string {
	last := byte('0')
	if token[len(token)-1] == '0' {
		last = '1'
	}
	return token[:len(token)-1] + string(last)
}

// 会员接口都由官网前端直接调用，不走开放接口门禁：接口契约里每个 /api/v1/member/ 路由都必须登记为一方路由
// （第三方登录回调按正则匹配）。新增会员接口漏登记时，官网调用会被门禁拒绝（403「API 未开放」）。
func TestEveryMemberRouteIsFirstParty(t *testing.T) {
	raw, err := os.ReadFile("../router/admin-openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	// 用合法样例替换路径参数，回调路由才能按真实请求的形式匹配。
	sample := strings.NewReplacer("{provider}", "github", "{appRef}", "1", "{scope}", "notify")
	checked := 0
	for path, operations := range spec.Paths {
		if !strings.HasPrefix(path, "/api/v1/member/") {
			continue
		}
		for method := range operations {
			method = strings.ToUpper(method)
			if method != "GET" && method != "POST" {
				continue
			}
			checked++
			concrete := sample.Replace(path)
			if !firstPartyAPIRoutes[method+" "+path] && !memberOAuthCallbackRoute(method, concrete) {
				t.Errorf("%s %s is a member route but is not registered as first-party", method, path)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no member routes found in the contract")
	}
}
