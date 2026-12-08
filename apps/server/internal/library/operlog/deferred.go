package operlog

import (
	"context"
	"math"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/logforward"
	"vogo/internal/model/do"
)

// 有的操作在请求返回后才真正结束：大文件上传在「开始上传」请求返回后，浏览器还要传分片、服务器还要在后台合并。
// 这类操作只记开始那次请求的一条日志：业务在请求里用 Defer 让这条日志保持「结果待确认」，
// 操作结束时用 FinishTx 写入最终结果。用户做了一次操作就只有一条日志，结果也是最终结果。

const (
	statusSucceeded = 1
	statusFailed    = 2
	statusPending   = 3
)

// Outcome 是延后写入的最终结果：是否成功，以及结果内容（按操作日志的规则脱敏后写进响应结果）。
type Outcome struct {
	Succeeded bool
	Result    any
}

// Reserved 返回本次请求在执行前写下的那条操作日志的编号。修改和下载请求在执行前写下日志；
// 没有经过操作日志中间件、或本次请求没有预先写下日志时拒绝，业务不能继续。
func Reserved(ctx context.Context) (int64, error) {
	recorder := recorderFrom(ctx)
	if recorder == nil || recorder.logID == 0 {
		return 0, unavailable()
	}
	return recorder.logID, nil
}

// Defer 让本次请求成功结束时不写结果，日志保持「结果待确认」，由 FinishTx 在操作结束时写入；请求失败时照常记失败。
// 只在业务已经记下日志编号、之后能写入结果时调用。
func Defer(ctx context.Context) {
	recorder := recorderFrom(ctx)
	if recorder == nil {
		g.Log().Error(ctx, "操作日志没有延后：调用前缺少 operlog.Reserved")
		return
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.deferred = true
}

// Deferred 返回本次请求的结果是否延后写入。
func (r *Recorder) Deferred() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.deferred
}

// FinishTx 在业务改为最终状态的同一事务里，把结果写进延后的那条日志：状态、结果内容、从请求开始算起的耗时和结束时间。
// 日志已经有结果时不再改动（同一结果只写一次）。
func FinishTx(ctx context.Context, tx gdb.TX, tenantID string, logID int64, outcome Outcome) error {
	pending := do.SysLog{Id: logID, TenantId: tenantID, Status: statusPending}
	value, err := dao.SysLog.Ctx(ctx).TX(tx).Fields(dao.SysLog.Columns().CreatedAt).Where(pending).LockUpdate().Value()
	if err != nil || value.IsEmpty() {
		return err
	}
	status := statusFailed
	if outcome.Succeeded {
		status = statusSucceeded
	}
	data := do.SysLog{
		Status:       status,
		ResponseBody: string(redactedJSON(outcome.Result)),
		Duration:     elapsedMilliseconds(value.GTime()),
		FinishedAt:   gtime.Now(),
	}
	if _, err := dao.SysLog.Ctx(ctx).TX(tx).Where(pending).Data(data).Update(); err != nil {
		return err
	}
	logforward.MarkNew(ctx, tenantID, logforward.Operation)
	return nil
}

// elapsedMilliseconds 返回从 started 到现在的毫秒数，不超过耗时列能存的最大值（约 24 天）。
func elapsedMilliseconds(started *gtime.Time) int {
	if started == nil {
		return 0
	}
	elapsed := time.Since(started.Time).Milliseconds()
	return int(min(max(elapsed, 0), math.MaxInt32))
}
