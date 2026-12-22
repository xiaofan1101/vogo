package openapi

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

const (
	// callLogBufferSize 是进程内等待写入的调用记录上限：满了就丢弃新记录，不阻塞调用。
	callLogBufferSize = 10000
	// callLogBatchSize、callLogFlushInterval 是每批最多写多少条、最长多久写一批。
	callLogBatchSize     = 500
	callLogFlushInterval = time.Second
	// callLogShutdownWait 是服务关闭时最多等多久把缓冲写完。
	callLogShutdownWait = 5 * time.Second
	// callLogDropWarnInterval 是缓冲满丢弃记录时警告日志的最小间隔。
	callLogDropWarnInterval = time.Minute
)

const (
	CallResultOK      = "ok"
	CallResultDenied  = "denied"
	CallResultLimited = "limited"
	CallResultError   = "error"
)

// CallRecord 是一次开放接口调用的记录，由门禁中间件在请求结束后生成。
type CallRecord struct {
	TenantId                                                                      string
	AppId, RegistrationId                                                         int64
	TokenKey, ApiCode, Method, Path, ClientIP, UserAgent, Result, Reason, TraceId string
	HTTPStatus, DurationMs                                                        int
	At                                                                            time.Time
}

// CallLogWriter 把调用记录攒成批，按租户分组写调用日志、累加用量统计；写入在后台协程里做，不拖慢调用。
type CallLogWriter struct {
	queue   chan CallRecord
	write   func(ctx context.Context, batch []CallRecord) error
	dropped atomic.Int64
	start   sync.Once
	// stop 让写入协程写完缓冲后退出，done 在它退出后关闭；没启动时都是 nil。
	stop context.CancelFunc
	done chan struct{}
}

var callLogWriter = newCallLogWriter(callLogBufferSize, writeCallBatch)

func newCallLogWriter(size int, write func(ctx context.Context, batch []CallRecord) error) *CallLogWriter {
	return &CallLogWriter{queue: make(chan CallRecord, size), write: write}
}

// CallLogs 返回进程内唯一的调用日志写入器。
func CallLogs() *CallLogWriter { return callLogWriter }

// Record 放进缓冲；不知道租户（凭据验签、定位都没过）的调用不记。缓冲满时丢弃并计数，返回 false。
func (w *CallLogWriter) Record(rec CallRecord) bool {
	if rec.TenantId == "" || rec.ApiCode == "" {
		return false
	}
	select {
	case w.queue <- rec:
		return true
	default:
		w.dropped.Add(1)
		return false
	}
}

// Start 启动后台写入协程，多次调用只启动一次；ctx 结束或调用 Shutdown 时把缓冲写完再退出。
func (w *CallLogWriter) Start(ctx context.Context) {
	w.start.Do(func() {
		runCtx, stop := context.WithCancel(ctx)
		w.stop, w.done = stop, make(chan struct{})
		go func() {
			defer close(w.done)
			w.run(runCtx)
		}()
	})
}

// Shutdown 在 HTTP 服务停止后、进程退出前调用：把缓冲里的记录写完，最多等 callLogShutdownWait。正式进程的启动 ctx 不会取消，
// 不调用它时每次停服都会丢掉最近一秒内的记录。
func (w *CallLogWriter) Shutdown(ctx context.Context) {
	if w.done == nil {
		return
	}
	w.stop()
	timer := time.NewTimer(callLogShutdownWait)
	defer timer.Stop()
	select {
	case <-w.done:
	case <-timer.C:
		g.Log().Warningf(ctx, "停服时开放接口调用日志没有写完 remaining=%d", len(w.queue))
	}
}

func (w *CallLogWriter) run(ctx context.Context) {
	// 写库不跟着 ctx 取消：停服的那一刻可能正在写一批，或者选中的是写入而不是退出，用已取消的 ctx 写会整批丢掉。
	writeCtx := context.WithoutCancel(ctx)
	ticker := time.NewTicker(callLogFlushInterval)
	defer ticker.Stop()
	batch := make([]CallRecord, 0, callLogBatchSize)
	var lastWarn time.Time
	flush := func(ctx context.Context) {
		if len(batch) == 0 {
			return
		}
		if err := w.write(ctx, batch); err != nil {
			g.Log().Warningf(ctx, "写开放接口调用日志失败 count=%d error=%s", len(batch), safelog.DiagnosticError(err))
		}
		batch = batch[:0]
	}
	for {
		select {
		case rec := <-w.queue:
			if batch = append(batch, rec); len(batch) >= callLogBatchSize {
				flush(writeCtx)
			}
		case <-ticker.C:
			flush(writeCtx)
			if time.Since(lastWarn) >= callLogDropWarnInterval {
				if n := w.dropped.Swap(0); n > 0 {
					g.Log().Warningf(ctx, "开放接口调用日志缓冲已满，丢弃了部分记录 dropped=%d", n)
					lastWarn = time.Now()
				}
			}
		case <-ctx.Done():
			drainCtx, cancel := context.WithTimeout(writeCtx, callLogShutdownWait)
			w.drain(drainCtx, &batch, flush)
			cancel()
			return
		}
	}
}

func (w *CallLogWriter) drain(ctx context.Context, batch *[]CallRecord, flush func(context.Context)) {
	for {
		select {
		case rec := <-w.queue:
			if *batch = append(*batch, rec); len(*batch) >= callLogBatchSize {
				flush(ctx)
			}
		default:
			flush(ctx)
			return
		}
	}
}

// writeCallBatch 按租户分组写入；排队期间进入维护的租户跳过（维护期间可能正在恢复，写会被恢复事务挡住）。
func writeCallBatch(ctx context.Context, batch []CallRecord) error {
	byTenant := map[string][]CallRecord{}
	for _, rec := range batch {
		byTenant[rec.TenantId] = append(byTenant[rec.TenantId], rec)
	}
	maintenance, err := tenancy.LoadMaintenanceTenants(ctx)
	if err != nil {
		return err
	}
	var firstErr error
	for tenant, records := range byTenant {
		if maintenance.Has(tenant) {
			continue
		}
		if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			return writeTenantCallsTx(ctx, tx, tenant, records)
		}); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

type usageKey struct {
	date    string
	appID   int64
	apiCode string
}

type usageCount struct {
	total, ok, denied, limited, failed, duration int64
}

func writeTenantCallsTx(ctx context.Context, tx gdb.TX, tenant string, records []CallRecord) error {
	rows := make([]do.OpenApiCallLog, 0, len(records))
	usage := map[usageKey]*usageCount{}
	for _, rec := range records {
		rows = append(rows, do.OpenApiCallLog{
			Id: snowflake.GenID(), TenantId: tenant, AppId: rec.AppId, TokenKey: rec.TokenKey, RegistrationId: rec.RegistrationId,
			ApiCode: rec.ApiCode, Method: rec.Method, Path: clip(rec.Path, 512), ClientIp: clip(rec.ClientIP, 64), UserAgent: clip(rec.UserAgent, 512),
			HttpStatus: rec.HTTPStatus, Result: rec.Result, Reason: rec.Reason, DurationMs: rec.DurationMs, TraceId: clip(rec.TraceId, 128),
		})
		key := usageKey{date: rec.At.UTC().Format(time.DateOnly), appID: rec.AppId, apiCode: rec.ApiCode}
		count := usage[key]
		if count == nil {
			count = &usageCount{}
			usage[key] = count
		}
		count.total++
		count.duration += int64(rec.DurationMs)
		switch rec.Result {
		case CallResultOK:
			count.ok++
		case CallResultDenied:
			count.denied++
		case CallResultLimited:
			count.limited++
		default:
			count.failed++
		}
	}
	if len(rows) > 0 {
		if _, err := dao.OpenApiCallLog.Ctx(ctx).TX(tx).Data(rows).Insert(); err != nil {
			return err
		}
	}
	for key, count := range usage {
		if err := upsertUsageTx(ctx, tx, tenant, key, count); err != nil {
			return err
		}
	}
	return nil
}

// upsertUsageSQL 累加一个应用一个接口一天的调用次数；表名不写 schema，落在本租户的分区上。
const upsertUsageSQL = `INSERT INTO open_api_usage_daily (id, tenant_id, stat_date, app_id, api_code, total, ok, denied, limited, error, duration_ms_sum)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (tenant_id, stat_date, app_id, api_code) DO UPDATE SET
  total = open_api_usage_daily.total + EXCLUDED.total, ok = open_api_usage_daily.ok + EXCLUDED.ok,
  denied = open_api_usage_daily.denied + EXCLUDED.denied, limited = open_api_usage_daily.limited + EXCLUDED.limited,
  error = open_api_usage_daily.error + EXCLUDED.error, duration_ms_sum = open_api_usage_daily.duration_ms_sum + EXCLUDED.duration_ms_sum,
  updated_at = now()`

func upsertUsageTx(ctx context.Context, tx gdb.TX, tenant string, key usageKey, count *usageCount) error {
	_, err := tx.Ctx(ctx).Exec(upsertUsageSQL, snowflake.GenID(), tenant, key.date, key.appID, key.apiCode,
		count.total, count.ok, count.denied, count.limited, count.failed, count.duration)
	return err
}

// clip 整理成能写进数据库的文字再截到列宽（按字符，不切断多字节字符）。User-Agent、路径由调用方填，可以有任意字节；PostgreSQL
// 不收非法的 UTF-8 和 0 字节，一条这样的记录会让整批写入失败，所以先去掉。
func clip(value string, limit int) string {
	value = strings.ReplaceAll(strings.ToValidUTF8(value, ""), "\x00", "")
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit])
}
