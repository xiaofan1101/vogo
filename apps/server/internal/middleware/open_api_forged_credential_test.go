package middleware

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/security/ratelimit"
	systemopenapi "vogo/internal/service/system/openapi"
)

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
	path := base + "/api/v1/configs/app/default/application"
	bearer := func(token string) http.Header { return http.Header{"Authorization": {"Bearer " + token}} }
	expectServed := func(step, token string) {
		t.Helper()
		response, envelope := rateLimitGet(t, path, bearer(token))
		if response.StatusCode != http.StatusOK || envelope.Code != consts.CodeSuccess {
			t.Fatalf("%s: status=%d code=%d, want the request served", step, response.StatusCode, envelope.Code)
		}
	}

	expectServed("credential in use before the attack", inUse)
	for i := range forgedOpenAPIRequests {
		response, envelope := rateLimitGet(t, path, bearer(tamperToken(newToken())))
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
