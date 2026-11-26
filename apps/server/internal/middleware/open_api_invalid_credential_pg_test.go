package middleware

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	"vogo/internal/security/ratelimit"
	systemservice "vogo/internal/service/system"
	"vogo/internal/testutil/pgtest"
)

// startOpenAPIGateServer 按 cmd.go 的顺序挂上全局限流和开放接口门禁，门禁使用真实的凭据校验（查库）。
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

// 格式合法但不存在的凭据每次都要门禁查库后才被拒绝。同一 IP 桶一分钟内鉴权失败达到上限后，开放接口请求在限流中间件
// 直接返回 429，不再进入门禁查库；每次换一个随机 Key ID、改用 publicKey 都绕不过去。
func TestOpenAPIInvalidCredentialsAreThrottledBeforeTheGatePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })
	// Redis 不可用时限流退回本进程计数，语义与 Redis 计数相同；测试不依赖也不污染共享 Redis。
	previous := rateLimiter
	rateLimiter = ratelimit.NewLimiter(func() (ratelimit.Store, error) { return nil, errors.New("redis is not used in this test") })
	t.Cleanup(func() { rateLimiter = previous })
	base := startOpenAPIGateServer(t)
	path := base + "/api/v1/configs/app/default/application"

	randomToken := func() http.Header {
		token, _, _, err := systemservice.NewManagedAPIToken()
		if err != nil {
			t.Fatal(err)
		}
		return http.Header{"Authorization": {"Bearer " + token}}
	}
	for i := range ratelimit.InvalidOpenAPICredentialsPerIP {
		response, envelope := rateLimitGet(t, path, randomToken())
		if response.StatusCode != http.StatusForbidden || envelope.Code != consts.CodeNoPermission {
			t.Fatalf("invalid credential %d must be rejected by the gate, status=%d code=%d", i, response.StatusCode, envelope.Code)
		}
	}
	for _, header := range []http.Header{randomToken(), nil} {
		url := path
		if header == nil {
			url += "?publicKey=pub_" + strings.Repeat("d", 32)
		}
		response, envelope := rateLimitGet(t, url, header)
		if response.StatusCode != http.StatusTooManyRequests || envelope.Code != consts.CodeTooManyRequests || response.Header.Get("Retry-After") == "" {
			t.Fatalf("after %d invalid credentials the IP must be throttled before the gate, status=%d code=%d retry=%q",
				ratelimit.InvalidOpenAPICredentialsPerIP, response.StatusCode, envelope.Code, response.Header.Get("Retry-After"))
		}
	}
}
