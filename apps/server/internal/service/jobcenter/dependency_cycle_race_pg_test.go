package jobcenter

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/pgtest"
)

func withDefaultTenantTx(ctx context.Context, fn func(context.Context, gdb.TX) error) error {
	return g.DB().Transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(txCtx, tx, consts.DefaultTenantId, "shared"); err != nil {
			return err
		}
		return fn(txCtx, tx)
	})
}

// 修复前两次保存各自只锁新依赖两端的任务，成环检查读不到对方尚未提交的依赖：已有 B→C、D→A 时，
// 同时提交“A 是 B 的父任务”和“C 是 D 的父任务”都会通过，形成环 A→B→C→D→A，触发后无限循环执行。
func TestConcurrentDependencySavesCannotFormACyclePostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	useJobPayloadTestKey(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1, Username: "admin"})
	var environment, a, b, c, d int64
	if err := withDefaultTenantTx(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var err error
		if environment, err = insertTaskEnvironmentTx(txCtx, tx, false); err != nil {
			return err
		}
		for _, id := range []*int64{&a, &b, &c, &d} {
			if *id, err = insertTestJobTx(txCtx, tx, testJob{EnvironmentID: environment, HandlerType: "http"}); err != nil {
				return err
			}
		}
		if err = insertJobDependencyTx(txCtx, tx, b, c, "completed"); err != nil {
			return err
		}
		return insertJobDependencyTx(txCtx, tx, d, a, "completed")
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.job_dependency WHERE tenant_id='default' AND (parent_job_id IN ($1,$2,$3,$4) OR child_job_id IN ($1,$2,$3,$4))", a, b, c, d)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.job_definition WHERE tenant_id='default' AND id IN ($1,$2,$3,$4)", a, b, c, d)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.agent_configuration WHERE tenant_id='default' AND runtime_environment_id=$1", environment)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.agent_runtime_environment WHERE tenant_id='default' AND id=$1", environment)
	})

	firstChecked, releaseFirst := make(chan struct{}), make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- withDefaultTenantTx(ctx, func(txCtx context.Context, tx gdb.TX) error {
			if err := authorizeJobDependenciesTx(txCtx, tx, consts.DefaultTenantId, jobDependencyChild{Id: b, HandlerType: "http", Persisted: true}, []int64{a}); err != nil {
				close(firstChecked)
				return err
			}
			if err := insertJobDependencyTx(txCtx, tx, a, b, "completed"); err != nil {
				close(firstChecked)
				return err
			}
			close(firstChecked)
			<-releaseFirst
			return nil
		})
	}()
	<-firstChecked
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- withDefaultTenantTx(ctx, func(txCtx context.Context, tx gdb.TX) error {
			if err := authorizeJobDependenciesTx(txCtx, tx, consts.DefaultTenantId, jobDependencyChild{Id: d, HandlerType: "http", Persisted: true}, []int64{c}); err != nil {
				return err
			}
			return insertJobDependencyTx(txCtx, tx, c, d, "completed")
		})
	}()
	// 第二次保存要么等第一次提交，要么（修复前）立刻通过。
	select {
	case err := <-secondDone:
		close(releaseFirst)
		<-firstDone
		t.Fatalf("the second save must wait for the dependency graph, it finished first with %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	close(releaseFirst)
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if err := <-secondDone; err == nil || !strings.Contains(err.Error(), "环") {
		t.Fatalf("after the first save commits, the second must detect the cycle, got %v", err)
	}
}
