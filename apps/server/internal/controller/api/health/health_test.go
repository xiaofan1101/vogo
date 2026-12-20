package health

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	healthv1 "vogo/api/api/health/v1"
	"vogo/internal/middleware"
	"vogo/internal/test/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func okProbe(context.Context) error { return nil }

func failProbe(context.Context) error {
	return errors.New("dial tcp 10.0.0.5:5432: connect: connection refused password=secret")
}

func newTestReadiness(database, redis probe) *readiness {
	return &readiness{database: database, redis: redis, masterKey: okProbe, timeout: probeTimeout, now: time.Now}
}

func TestReadinessReportsEachDependency(t *testing.T) {
	for _, tc := range []struct {
		name            string
		database, redis probe
		want            healthv1.HealthRes
	}{
		{"all ok", okProbe, okProbe, healthv1.HealthRes{Status: "ok", Checks: healthv1.HealthChecks{Database: "ok", Redis: "ok", MasterKey: "ok"}}},
		{"database down", failProbe, okProbe, healthv1.HealthRes{Status: "unavailable", Checks: healthv1.HealthChecks{Database: "fail", Redis: "ok", MasterKey: "ok"}}},
		{"redis down", okProbe, failProbe, healthv1.HealthRes{Status: "unavailable", Checks: healthv1.HealthChecks{Database: "ok", Redis: "fail", MasterKey: "ok"}}},
		{"both down", failProbe, failProbe, healthv1.HealthRes{Status: "unavailable", Checks: healthv1.HealthChecks{Database: "fail", Redis: "fail", MasterKey: "ok"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := newTestReadiness(tc.database, tc.redis).check(context.Background()); got != tc.want {
				t.Fatalf("check() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

// 本节点缺当前本地主密钥（别的在线节点有）时不就绪，负载均衡不再把请求发过来；数据库和 Redis 照常报告。
func TestReadinessFailsWhenThisNodeLacksTheCurrentMasterKey(t *testing.T) {
	r := newTestReadiness(okProbe, okProbe)
	r.masterKey = failProbe
	want := healthv1.HealthRes{Status: "unavailable", Checks: healthv1.HealthChecks{Database: "ok", Redis: "ok", MasterKey: "fail"}}
	if got := r.check(context.Background()); got != want {
		t.Fatalf("check() = %#v, want %#v", got, want)
	}
}

// 依赖卡住时按超时判失败，不让探活方等到自己超时；panic 也只算这一项失败。
func TestReadinessFailsSlowOrPanickingProbes(t *testing.T) {
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	hanging := func(context.Context) error { <-block; return nil }
	panicking := func(context.Context) error { panic("driver bug") }
	r := newTestReadiness(hanging, panicking)
	r.timeout = 50 * time.Millisecond
	started := time.Now()
	got := r.check(context.Background())
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("a hanging probe must be cut off at the timeout, took %s", elapsed)
	}
	want := healthv1.HealthRes{Status: "unavailable", Checks: healthv1.HealthChecks{Database: "fail", Redis: "fail", MasterKey: "ok"}}
	if got != want {
		t.Fatalf("check() = %#v, want %#v", got, want)
	}
}

// 1 秒内的请求复用上次结果，过期后重新检查。
func TestReadinessReusesRecentResult(t *testing.T) {
	var calls atomic.Int32
	counting := func(context.Context) error { calls.Add(1); return nil }
	now := time.Unix(1_700_000_000, 0)
	r := newTestReadiness(counting, okProbe)
	r.now = func() time.Time { return now }
	r.check(context.Background())
	now = now.Add(resultReuseWindow - time.Millisecond)
	r.check(context.Background())
	if calls.Load() != 1 {
		t.Fatalf("checks within %s must reuse the result, database probed %d times", resultReuseWindow, calls.Load())
	}
	now = now.Add(time.Millisecond)
	r.check(context.Background())
	if calls.Load() != 2 {
		t.Fatalf("an expired result must be refreshed, database probed %d times", calls.Load())
	}
}

// 真实的 PostgreSQL（Server 自己的连接执行 SELECT 1）与 Redis（PING）都可用时返回 ok。
func TestReadinessAgainstRealDependencies(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to probe the integration PostgreSQL and Redis")
	}
	got := newTestReadiness(pingDatabase, pingRedis).check(context.Background())
	want := healthv1.HealthRes{Status: statusOK, Checks: healthv1.HealthChecks{Database: checkOK, Redis: checkOK, MasterKey: checkOK}}
	if got != want {
		t.Fatalf("check() = %#v, want %#v", got, want)
	}
}

// 经过统一响应中间件后，正文仍是 {status, checks}：200 和 503 结构相同，不套统一信封，不带错误详情。
func TestHealthEndpointsWriteRawStatusBodies(t *testing.T) {
	health := NewV1().(*ControllerV1)

	base := startHealthServer(t, health)

	for _, tc := range []struct {
		name       string
		database   probe
		path       string
		wantStatus int
		wantBody   string
	}{
		{"ready", okProbe, "/api/v1/health", http.StatusOK, `{"status":"ok","checks":{"database":"ok","redis":"ok","masterKey":"ok"}}`},
		{"not ready", failProbe, "/api/v1/health", http.StatusServiceUnavailable, `{"status":"unavailable","checks":{"database":"fail","redis":"ok","masterKey":"ok"}}`},
		{"live while dependencies are down", failProbe, "/api/v1/health/live", http.StatusOK, `{"status":"ok"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			health.readiness = newTestReadiness(tc.database, okProbe)
			response, err := http.Get(base + tc.path)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != tc.wantStatus || string(body) != tc.wantBody {
				t.Fatalf("GET %s = %d %s, want %d %s", tc.path, response.StatusCode, body, tc.wantStatus, tc.wantBody)
			}
			if response.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("health responses must not be cached, Cache-Control=%q", response.Header.Get("Cache-Control"))
			}
		})
	}
}

func startHealthServer(t *testing.T, health *ControllerV1) string {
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
	server.Use(middleware.ResponseHandler)
	server.Group("/api/v1", func(group *ghttp.RouterGroup) {
		group.Bind(health.Health)
		group.Bind(health.Live)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
}
