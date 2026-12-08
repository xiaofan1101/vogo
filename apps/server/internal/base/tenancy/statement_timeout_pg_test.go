package tenancy

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/testutil/pgtest"
)

func configureStatementTimeoutDB(t *testing.T) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })
}

func showStatementTimeout(t *testing.T, ctx context.Context) string {
	t.Helper()
	var timeout string
	err := Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		value, err := tx.GetValue("SHOW statement_timeout")
		timeout = value.String()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return timeout
}

// HTTP 请求上下文开启的租户事务带语句超时，后台任务的上下文不带；超时只在事务内生效，不会留在连接池的连接上。
func TestRequestTenantTransactionsSetStatementTimeoutPostgres(t *testing.T) {
	configureStatementTimeoutDB(t)
	if got := showStatementTimeout(t, WithRequestStatementTimeout(context.Background())); got != "30s" {
		t.Fatalf("request tenant transaction statement_timeout = %q, want 30s", got)
	}
	if got := showStatementTimeout(t, context.Background()); got == "30s" {
		t.Fatal("background tenant transactions must not inherit the request statement timeout")
	}
	value, err := g.DB().GetValue(context.Background(), "SHOW statement_timeout")
	if err != nil || value.String() == "30s" {
		t.Fatalf("the statement timeout must end with its transaction, got %v err=%v", value, err)
	}
}

// 超过上限的语句被数据库取消，事务以错误结束。
func TestRequestStatementTimeoutCancelsSlowStatementsPostgres(t *testing.T) {
	configureStatementTimeoutDB(t)
	ctx := withStatementTimeout(context.Background(), 100*time.Millisecond)
	started := time.Now()
	err := Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.Exec("SELECT pg_sleep(2)")
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "statement timeout") {
		t.Fatalf("a statement beyond the timeout must be canceled, got %v", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("the slow statement ran for %s despite the timeout", elapsed)
	}
}
