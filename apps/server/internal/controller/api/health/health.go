// Package health 提供不需要登录的存活检查和就绪检查，供容器、systemd 探活脚本和负载均衡使用。
//
// 两个接口的正文都不经统一信封包装，直接是 v1.HealthRes / v1.LiveRes：探活方只看 HTTP 状态码，
// 也能直接读 status 字段。响应不带错误详情、连接信息和版本号，失败原因只写服务端日志。
package health

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/api/health/v1"
	"vogo/internal/library/safelog"
	encryptionservice "vogo/internal/service/encryption"
)

const (
	// probeTimeout 是每项依赖检查的上限。探活方的超时一般是 3～5 秒（镜像 HEALTHCHECK 为 5 秒），
	// 两项并行检查，2 秒内拿不到结果就按失败返回，探活方总能收到明确的 503，而不是自己超时。
	probeTimeout = 2 * time.Second
	// resultReuseWindow 内的请求共用最近一次检查结果，正在检查时后来的请求等它完成后直接用结果：
	// 接口不需要登录也不限流，匿名请求再多，对数据库和 Redis 每秒也最多各检查一次。
	resultReuseWindow = time.Second

	statusOK          = "ok"
	statusUnavailable = "unavailable"
	checkOK           = "ok"
	checkFail         = "fail"
)

// probe 检查一项依赖，返回 nil 表示可用。
type probe func(ctx context.Context) error

// readiness 执行就绪检查并在 resultReuseWindow 内复用结果。
type readiness struct {
	database  probe
	redis     probe
	masterKey probe
	timeout   time.Duration
	now       func() time.Time

	mu        sync.Mutex
	checkedAt time.Time
	result    v1.HealthRes
}

var Health = cHealth{readiness: &readiness{database: pingDatabase, redis: pingRedis, masterKey: encryptionservice.MasterKeyReadiness,
	timeout: probeTimeout, now: time.Now}}

type cHealth struct{ readiness *readiness }

// Check 检查数据库、Redis 和主密钥就绪状态。本机主密钥尚未确认可用且有健康节点可接管时，返回 503。
func (c *cHealth) Check(ctx context.Context, _ *v1.HealthReq) (*v1.HealthRes, error) {
	result := c.readiness.check(ctx)
	status := http.StatusOK
	if result.Status != statusOK {
		status = http.StatusServiceUnavailable
	}
	writeRaw(ctx, status, result)
	return nil, nil
}

// Live 是存活检查：只要进程能处理请求就返回 200，不访问任何依赖，依赖故障时不会让编排工具重启进程。
func (c *cHealth) Live(ctx context.Context, _ *v1.LiveReq) (*v1.LiveRes, error) {
	writeRaw(ctx, http.StatusOK, v1.LiveRes{Status: statusOK})
	return nil, nil
}

// writeRaw 直接写出 JSON 正文：统一响应中间件看到已有正文就不再包装，503 也保留同样的正文结构。
func writeRaw(ctx context.Context, status int, body any) {
	r := ghttp.RequestFromCtx(ctx)
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Status = status
	r.Response.WriteJson(body)
}

func (r *readiness) check(ctx context.Context) v1.HealthRes {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.checkedAt.IsZero() && r.now().Sub(r.checkedAt) < resultReuseWindow {
		return r.result
	}
	// 检查不跟随单个请求取消：调用方断开时这次结果仍要给等待中的其他请求使用。
	ctx = context.WithoutCancel(ctx)
	var (
		wg                                  sync.WaitGroup
		databaseErr, redisErr, masterKeyErr error
	)
	wg.Add(3)
	go func() { defer wg.Done(); databaseErr = runProbe(ctx, r.timeout, r.database) }()
	go func() { defer wg.Done(); redisErr = runProbe(ctx, r.timeout, r.redis) }()
	go func() { defer wg.Done(); masterKeyErr = runProbe(ctx, r.timeout, r.masterKey) }()
	wg.Wait()

	result := v1.HealthRes{
		Status: statusOK,
		Checks: v1.HealthChecks{Database: checkResult(ctx, "database", databaseErr), Redis: checkResult(ctx, "redis", redisErr),
			MasterKey: checkResult(ctx, "masterKey", masterKeyErr)},
	}
	if databaseErr != nil || redisErr != nil || masterKeyErr != nil {
		result.Status = statusUnavailable
	}
	r.result, r.checkedAt = result, r.now()
	return result
}

func checkResult(ctx context.Context, name string, err error) string {
	if err == nil {
		return checkOK
	}
	g.Log().Warningf(ctx, "就绪检查失败 check=%s error=%s", name, safelog.DiagnosticError(err))
	return checkFail
}

// runProbe 在 timeout 内等待检查结果。驱动不一定按 context 截止时间中断网络读写（例如 Redis 客户端
// 默认只按自己的读超时），所以到时间直接返回超时，留下的那次调用在驱动自身超时后结束。
func runProbe(ctx context.Context, timeout time.Duration, check probe) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				done <- gerror.Newf("检查时发生 panic: %v", recovered)
			}
		}()
		done <- check(ctx)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return gerror.Wrapf(ctx.Err(), "检查超过 %s", timeout)
	}
}

// pingDatabase 用 Server 业务连接池（database.default）执行 SELECT 1。
func pingDatabase(ctx context.Context) error {
	db, err := g.DB().Master()
	if err != nil {
		return err
	}
	var one int
	return db.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}

// pingRedis 用 Server 的 Redis 连接（redis.default）执行 PING。
func pingRedis(ctx context.Context) error {
	value, err := g.Redis().Do(ctx, "PING")
	if err != nil {
		return err
	}
	if !strings.EqualFold(value.String(), "PONG") {
		return gerror.New("PING 返回了意外的结果")
	}
	return nil
}
