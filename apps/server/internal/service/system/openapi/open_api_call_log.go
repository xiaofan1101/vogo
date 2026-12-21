package openapi

import (
	"context"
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
	// UsageOnly 为 true 时只计入用量统计、不逐条记录：成功的配置订阅请求（长轮询正常返回）是调用的绝大多数，逐条记没有排障价值。
	UsageOnly bool
}

// CallLogWriter 把调用记录攒成批，按租户分组写调用日志、累加用量统计；写入在后台协程里做，不拖慢调用。
type CallLogWriter struct {
	queue   chan CallRecord
	dropped atomic.Int64
	start   sync.Once
}

var callLogWriter = &CallLogWriter{queue: make(chan CallRecord, callLogBufferSize)}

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

// Start 启动后台写入协程，多次调用只启动一次；ctx 结束时最多等 callLogShutdownWait 把缓冲写完。
func (w *CallLogWriter) Start(ctx context.Context) {
	w.start.Do(func() { go w.run(ctx) })
}

func (w *CallLogWriter) run(ctx context.Context) {
	ticker := time.NewTicker(callLogFlushInterval)
	defer ticker.Stop()
	batch := make([]CallRecord, 0, callLogBatchSize)
	var lastWarn time.Time
	flush := func(ctx context.Context) {
		if len(batch) == 0 {
			return
		}
		if err := writeCallBatch(ctx, batch); err != nil {
			g.Log().Warningf(ctx, "写开放接口调用日志失败 count=%d error=%s", len(batch), safelog.DiagnosticError(err))
		}
		batch = batch[:0]
	}
	for {
		select {
		case rec := <-w.queue:
			if batch = append(batch, rec); len(batch) >= callLogBatchSize {
				flush(ctx)
			}
		case <-ticker.C:
			flush(ctx)
			if time.Since(lastWarn) >= callLogDropWarnInterval {
				if n := w.dropped.Swap(0); n > 0 {
					g.Log().Warningf(ctx, "开放接口调用日志缓冲已满，丢弃了部分记录 dropped=%d", n)
					lastWarn = time.Now()
				}
			}
		case <-ctx.Done():
			drainCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callLogShutdownWait)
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

// Flush 立即把缓冲里的记录写完，测试用。
func (w *CallLogWriter) Flush(ctx context.Context) error {
	batch := []CallRecord{}
	for {
		select {
		case rec := <-w.queue:
			batch = append(batch, rec)
		default:
			if len(batch) == 0 {
				return nil
			}
			return writeCallBatch(ctx, batch)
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
		if !rec.UsageOnly {
			rows = append(rows, do.OpenApiCallLog{
				Id: snowflake.GenID(), TenantId: tenant, AppId: rec.AppId, TokenKey: rec.TokenKey, RegistrationId: rec.RegistrationId,
				ApiCode: rec.ApiCode, Method: rec.Method, Path: clip(rec.Path, 512), ClientIp: clip(rec.ClientIP, 64), UserAgent: clip(rec.UserAgent, 512),
				HttpStatus: rec.HTTPStatus, Result: rec.Result, Reason: rec.Reason, DurationMs: rec.DurationMs, TraceId: clip(rec.TraceId, 128),
			})
		}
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

// clip 截到列宽（按字符），不切断多字节字符。
func clip(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit])
}
