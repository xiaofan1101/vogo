package tenancy

import (
	"context"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
)

// RequestStatementTimeout 是 HTTP 请求里单条 SQL 的执行上限。接口查询按分页和索引设计，正常在毫秒到秒级完成；
// 30 秒内没有结束的语句说明缺少条件或被锁阻塞，继续等待只会占住连接池和行锁。按语句计时，不限制整个事务，
// 由多条短语句组成的导入、批量操作不受影响。后台定时任务和 worker 的上下文没有这个标记，不受限制。
const RequestStatementTimeout = 30 * time.Second

type statementTimeoutKey struct{}

// WithRequestStatementTimeout 标记上下文来自 HTTP 请求，之后在它上面开启的租户事务都设置 statement_timeout。
func WithRequestStatementTimeout(ctx context.Context) context.Context {
	return withStatementTimeout(ctx, RequestStatementTimeout)
}

func withStatementTimeout(ctx context.Context, timeout time.Duration) context.Context {
	return context.WithValue(ctx, statementTimeoutKey{}, timeout)
}

// StatementTimeout 返回上下文上的请求语句超时；没有 HTTP 请求标记时 ok 为 false。
func StatementTimeout(ctx context.Context) (time.Duration, bool) {
	timeout, ok := ctx.Value(statementTimeoutKey{}).(time.Duration)
	return timeout, ok && timeout > 0
}

// ApplyStatementTimeoutTx 以 SET LOCAL 的语义在事务内设置语句超时，事务结束自动恢复连接原值；
// 上下文没有 HTTP 请求标记时不做任何事。
func ApplyStatementTimeoutTx(ctx context.Context, tx gdb.TX) error {
	timeout, ok := StatementTimeout(ctx)
	if !ok {
		return nil
	}
	_, err := tx.ExecContext(ctx, "SELECT set_config('statement_timeout', $1, true)", strconv.FormatInt(timeout.Milliseconds(), 10))
	return err
}
