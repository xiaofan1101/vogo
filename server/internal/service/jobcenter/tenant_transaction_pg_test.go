package jobcenter

import (
	"context"
	"os"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/tenancy"
	"vogo/internal/test/pgtest"
)

// 修复前任务中心自开的租户事务不设置语句超时，HTTP 请求里的慢语句会一直占住连接和行锁。
func TestJobCenterTenantTransactionAppliesRequestStatementTimeoutPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	show := func(ctx context.Context) string {
		t.Helper()
		var timeout string
		err := (&Service{configSvc: Default().configSvc}).withTenant(ctx, consts.DefaultTenantId, func(txCtx context.Context, tx gdb.TX) error {
			value, err := tx.GetValue("SHOW statement_timeout")
			timeout = value.String()
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return timeout
	}
	if got := show(tenancy.WithRequestStatementTimeout(context.Background())); got != "30s" {
		t.Fatalf("request jobcenter tenant transaction statement_timeout = %q, want 30s", got)
	}
	if got := show(context.Background()); got == "30s" {
		t.Fatal("background jobcenter tenant transactions must not use the request statement timeout")
	}
}
