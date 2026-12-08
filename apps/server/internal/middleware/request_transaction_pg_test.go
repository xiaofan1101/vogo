package middleware

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/tenancy"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 请求事务里登记的提交后动作（例如清缓存）在提交成功后才执行，此时其他连接已能读到新数据；回滚时不执行。
func TestAfterCommitActionsRunOnceTheRequestTransactionCommitsPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })
	ctx := context.Background()
	tenantID := "commit_" + strconv.FormatInt(snowflake.GenID(), 10)
	t.Cleanup(func() { _, _ = g.DB().Exec(ctx, "DELETE FROM public.tenant WHERE id=$1", tenantID) })

	visible := false
	err = runInRequestTransaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.Exec("INSERT INTO public.tenant (id, name, status) VALUES ($1, 'after commit', 1)", tenantID); err != nil {
			return err
		}
		tenancy.AfterCommit(ctx, func(context.Context) {
			count, _ := g.DB().GetCount(context.Background(), "SELECT COUNT(*) FROM public.tenant WHERE id=$1", tenantID)
			visible = count == 1
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !visible {
		t.Fatal("the after-commit action must run after the data is committed")
	}

	ran := false
	failure := errors.New("rolled back")
	err = runInRequestTransaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenancy.AfterCommit(ctx, func(context.Context) { ran = true })
		return failure
	})
	if !errors.Is(err, failure) || ran {
		t.Fatalf("a rolled back request must not run after-commit actions, err=%v ran=%v", err, ran)
	}
}

// HTTP 请求事务设置租户隔离时同时设置语句超时（请求上下文由 RequestStatementTimeout 中间件标记）；没有标记时不设置。
func TestRequestTransactionSetsStatementTimeoutPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })
	show := func(ctx context.Context) string {
		var timeout string
		err := runInRequestTransaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if err := tenancy.SetTenantScopeTx(ctx, tx, "default"); err != nil {
				return err
			}
			searchPath, err := tx.GetValue("SHOW search_path")
			if err != nil {
				return err
			}
			if searchPath.String() != "shared, public" {
				return fmt.Errorf("tenant search_path = %q, want shared, public", searchPath.String())
			}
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
		t.Fatalf("request transaction statement_timeout = %q, want 30s", got)
	}
	if got := show(context.Background()); got == "30s" {
		t.Fatal("a transaction without the request marker must keep the database default")
	}
}
