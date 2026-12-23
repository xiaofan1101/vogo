package cron

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/servernode"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemmaintenance "vogo/internal/service/system/maintenance"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func newCronQueueFixture(t *testing.T) (context.Context, string, int64, string) {
	t.Helper()
	tenant := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant})
	id := snowflake.GenID()
	handler := fmt.Sprintf("cron_fixture_%d", id)
	Default().Register(handler, func(context.Context) error { return nil })
	t.Cleanup(func() {
		Default().mu.Lock()
		delete(Default().registry, handler)
		Default().mu.Unlock()
		if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			if _, err := tx.ExecContext(ctx, `DELETE FROM sys_cron_log WHERE tenant_id=$1`, tenant); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `DELETE FROM sys_cron WHERE tenant_id=$1`, tenant)
			return err
		}); err != nil {
			t.Error(err)
		}
	})
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO sys_cron (id,tenant_id,name,invoke_target,cron_expression,misfire_policy,concurrent,status)
			VALUES($1,$2,'调度回归',$3,'* * * * * *',1,false,1)`, id, tenant, handler)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return ctx, tenant, id, handler
}

func cronFixtureTx(t *testing.T, ctx context.Context, tenant string, fn func(context.Context, gdb.TX) error) {
	t.Helper()
	if err := tenancy.WithTenantContext(ctx, tenant, fn); err != nil {
		t.Fatal(err)
	}
}

func TestCronTwoSchedulersClaimOneOccurrencePostgres(t *testing.T) {
	ctx, tenant, id, handler := newCronQueueFixture(t)
	now := time.Now().UTC().Truncate(time.Second)
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, `UPDATE sys_cron SET next_trigger_at=$3 WHERE tenant_id=$1 AND id=$2`, tenant, id, now.Add(-time.Minute))
		return err
	})
	var wg sync.WaitGroup
	errors := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			engine := &CronEngineService{registry: map[string]CronFunc{handler: func(context.Context) error { return nil }}}
			errors <- tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error { return engine.scheduleDueCronTx(ctx, tx, tenant, now) })
		}()
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		count, err := tx.Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_cron_log WHERE tenant_id=$1 AND task_id=$2`, tenant, id).Value()
		if err != nil {
			return err
		}
		if count.Int() != 1 {
			return fmt.Errorf("one occurrence became %d executions", count.Int())
		}
		return nil
	})
}

func TestCronDefinitionChangeCancelsRemoteQueuedAndRunningPostgres(t *testing.T) {
	ctx, tenant, id, handler := newCronQueueFixture(t)
	if err := NewCronService().RunNow(ctx, id, "cron-queued-request-0001"); err != nil {
		t.Fatal(err)
	}
	if err := NewCronService().Update(ctx, &model.CronUpdateInput{Id: id, CronCreateInput: model.CronCreateInput{Name: "已修改", GroupName: "default", InvokeTarget: handler, CronExpression: "0 * * * * *", MisfirePolicy: 1, Status: 1}}); err != nil {
		t.Fatal(err)
	}
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		run, err := claimCronExecutionTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if run.Id != 0 {
			return fmt.Errorf("another instance claimed a stale definition")
		}
		status, err := tx.Ctx(ctx).Raw(`SELECT status FROM sys_cron_log WHERE tenant_id=$1 AND request_id=$2`, tenant, "manual:cron-queued-request-0001").Value()
		if err == nil && status.Int() != cronCancelled {
			return fmt.Errorf("old queued execution status=%d", status.Int())
		}
		return err
	})
	if err := NewCronService().RunNow(ctx, id, "cron-running-request-0002"); err != nil {
		t.Fatal(err)
	}
	var run cronExecution
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		run, err = claimCronExecutionTx(ctx, tx, tenant)
		return err
	})
	if run.Id == 0 {
		t.Fatal("execution was not claimed")
	}
	if err := renewCronExecution(ctx, run); err != nil {
		t.Fatal(err)
	}
	if err := NewCronService().SetStatus(ctx, []int64{id}, 2); err != nil {
		t.Fatal(err)
	}
	if err := renewCronExecution(ctx, run); err == nil {
		t.Fatal("remote owner kept renewing a disabled task")
	}
}

func TestCronRestartRecoversQueuedButDoesNotReplayUncertainRunPostgres(t *testing.T) {
	ctx, tenant, id, _ := newCronQueueFixture(t)
	if err := NewCronService().RunNow(ctx, id, "cron-restart-request-0001"); err != nil {
		t.Fatal(err)
	}
	var run cronExecution
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		run, err = claimCronExecutionTx(ctx, tx, tenant)
		return err
	})
	if run.Id == 0 {
		t.Fatal("persisted queue was not claimable after losing process memory")
	}
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, `UPDATE sys_cron_log SET lease_until=NOW()-INTERVAL '1 second' WHERE tenant_id=$1 AND id=$2`, tenant, run.Id); err != nil {
			return err
		}
		if err := recoverCronExecutionsTx(ctx, tx, tenant); err != nil {
			return err
		}
		again, err := claimCronExecutionTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if again.Id != 0 {
			return fmt.Errorf("expired running execution was replayed")
		}
		status, err := tx.Ctx(ctx).Raw(`SELECT status FROM sys_cron_log WHERE tenant_id=$1 AND id=$2`, tenant, run.Id).Value()
		if err == nil && status.Int() != cronUnknown {
			return fmt.Errorf("lost run status=%d", status.Int())
		}
		return err
	})
	if err := NewCronService().RetryLog(ctx, run.Id); err == nil {
		t.Fatal("uncertain external effect was blindly retried")
	}
	if err := renewCronExecution(ctx, run); err == nil {
		t.Fatal("expired owner regained execution rights")
	}
}

func TestCronManualAndRetryRequestsAreIdempotentPostgres(t *testing.T) {
	ctx, tenant, id, _ := newCronQueueFixture(t)
	const request = "cron-idempotent-request-0001"
	for range 2 {
		if err := NewCronService().RunNow(ctx, id, request); err != nil {
			t.Fatal(err)
		}
	}
	var original cronExecution
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		original, err = claimCronExecutionTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE sys_cron_log SET status=2,error='test failure',finished_at=NOW(),lease_until=NULL WHERE tenant_id=$1 AND id=$2`, tenant, original.Id)
		return err
	})
	for range 2 {
		if err := NewCronService().RetryLog(ctx, original.Id); err != nil {
			t.Fatal(err)
		}
	}
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		count, err := tx.Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_cron_log WHERE tenant_id=$1 AND task_id=$2`, tenant, id).Value()
		if err == nil && count.Int() != 2 {
			return fmt.Errorf("repeated manual/retry requests created %d records", count.Int())
		}
		return err
	})
	if err := NewCronService().Delete(ctx, []int64{id}); err != nil {
		t.Fatal(err)
	}
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		run, err := claimCronExecutionTx(ctx, tx, tenant)
		if err == nil && run.Id != 0 {
			return fmt.Errorf("deleted task remained executable")
		}
		return err
	})
}

func TestCronTwoWorkersCannotExecuteSameRunPostgres(t *testing.T) {
	ctx, tenant, id, handler := newCronQueueFixture(t)
	if err := NewCronService().RunNow(ctx, id, "cron-worker-request-0001"); err != nil {
		t.Fatal(err)
	}
	claimed := make(chan cronExecution, 2)
	workerErrors := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var run cronExecution
			err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
				var err error
				run, err = claimCronExecutionTx(ctx, tx, tenant)
				return err
			})
			claimed <- run
			workerErrors <- err
		}()
	}
	wg.Wait()
	close(claimed)
	close(workerErrors)
	for err := range workerErrors {
		if err != nil {
			t.Fatal(err)
		}
	}
	var owner cronExecution
	owners := 0
	for run := range claimed {
		if run.Id > 0 {
			owner = run
			owners++
		}
	}
	if owners != 1 {
		t.Fatalf("one execution acquired by %d workers", owners)
	}
	called := false
	engine := &CronEngineService{registry: map[string]CronFunc{handler: func(ctx context.Context) error {
		if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
			return fmt.Errorf("handler inherited a database transaction")
		}
		called = true
		return nil
	}}}
	engine.executeCronRun(ctx, owner)
	if !called {
		t.Fatal("claimed handler was not executed")
	}
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		status, err := tx.Ctx(ctx).Raw(`SELECT status FROM sys_cron_log WHERE tenant_id=$1 AND id=$2`, tenant, owner.Id).Value()
		if err == nil && status.Int() != cronSucceeded {
			return fmt.Errorf("handler result was not persisted: %d", status.Int())
		}
		return err
	})
	if err := renewCronExecution(ctx, owner); err == nil {
		t.Fatal("completed worker retained execution ownership")
	}
}

func TestCronRetentionRemovesCancelledQueueButKeepsActiveWorkPostgres(t *testing.T) {
	ctx, tenant, id, handler := newCronQueueFixture(t)
	if err := NewCronService().RunNow(ctx, id, "cron-retention-request-0001"); err != nil {
		t.Fatal(err)
	}
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, `UPDATE sys_cron_log SET created_at=NOW()-INTERVAL '200 days' WHERE tenant_id=$1 AND task_id=$2`, tenant, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sys_cron_log
			(id,tenant_id,task_id,definition_version,task_name,invoke_target,status,trigger_kind,request_id,created_at,finished_at)
			VALUES($1,$2,$3,1,'cancelled',$4,4,'manual','cancelled-retention',NOW()-INTERVAL '200 days',NOW()-INTERVAL '200 days')`, snowflake.GenID(), tenant, id, handler); err != nil {
			return err
		}
		if err := systemmaintenance.DeleteTenantRetentionBatchesTx(ctx, tx, "sys_cron_log", "created_at", tenant, time.Now().AddDate(0, 0, -180)); err != nil {
			return err
		}
		rows, err := tx.Ctx(ctx).GetAll(`SELECT status FROM sys_cron_log WHERE tenant_id=$1 AND task_id=$2`, tenant, id)
		if err == nil && (len(rows) != 1 || rows[0]["status"].Int() != cronQueued) {
			return fmt.Errorf("retention did not preserve exactly the active queue record")
		}
		return err
	})
}

func TestCronLateSuccessCannotOverrideLostExecutionRightsPostgres(t *testing.T) {
	for _, invalidation := range []string{"lease", "timeout", "disabled"} {
		t.Run(invalidation, func(t *testing.T) {
			ctx, tenant, id, handler := newCronQueueFixture(t)
			if err := NewCronService().RunNow(ctx, id, "cron-late-success-request-0001"); err != nil {
				t.Fatal(err)
			}
			var run cronExecution
			cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
				var err error
				run, err = claimCronExecutionTx(ctx, tx, tenant)
				return err
			})
			engine := &CronEngineService{registry: map[string]CronFunc{handler: func(ctx context.Context) error {
				// Simulate rights changing after the last heartbeat, before the
				// callback returns success and before any recovery scan runs.
				if invalidation == "disabled" {
					return NewCronService().SetStatus(ctx, []int64{id}, 2)
				}
				return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
					column := "lease_until"
					if invalidation == "timeout" {
						column = "timeout_at"
					}
					_, err := tx.ExecContext(ctx, "UPDATE sys_cron_log SET "+column+"=NOW()-INTERVAL '1 second' WHERE tenant_id=$1 AND id=$2", tenant, run.Id)
					return err
				})
			}}}
			engine.executeCronRun(ctx, run)
			cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
				status, err := tx.Ctx(ctx).Raw(`SELECT status FROM sys_cron_log WHERE tenant_id=$1 AND id=$2`, tenant, run.Id).Value()
				if err == nil && status.Int() != cronUnknown {
					return fmt.Errorf("late success survived %s invalidation: status=%d", invalidation, status.Int())
				}
				return err
			})
		})
	}
}

func TestCronQueueRuntimeRoleCannotReadOrClaimAnotherTenantPostgres(t *testing.T) {
	ctx, tenant, _, _ := newCronQueueFixture(t)
	otherCtx, _, otherID, _ := newCronQueueFixture(t)
	if err := NewCronService().RunNow(otherCtx, otherID, "cron-isolation-request-0001"); err != nil {
		t.Fatal(err)
	}
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, `SET LOCAL ROLE vogo_app`); err != nil {
			return err
		}
		bypass, err := tx.Ctx(ctx).Raw(`SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname=current_user`).Value()
		if err != nil {
			return err
		}
		if bypass.Bool() {
			return fmt.Errorf("runtime role bypasses tenant row security")
		}
		count, err := tx.Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_cron_log WHERE task_id=$1`, otherID).Value()
		if err != nil {
			return err
		}
		if count.Int() != 0 {
			return fmt.Errorf("RLS exposed another tenant's queued execution")
		}
		run, err := claimCronExecutionTx(ctx, tx, tenant)
		if err == nil && run.Id != 0 {
			return fmt.Errorf("worker claimed another tenant's queued execution")
		}
		return err
	})
}

// 两个任务同时用同一个请求编号「立即执行」：先到的一方写入执行记录还没提交时，后到的一方锁的是另一个任务，
// 查请求编号也看不到未提交的记录，只能在唯一约束上等先到的一方提交。等到之后它要发现编号已被别的任务占用，
// 报 cron.request_id_used；当成重复提交静默成功的话，调用方会以为第二个任务已经排上队。
func TestCronConcurrentRequestIDReuseAcrossTasksIsRejectedPostgres(t *testing.T) {
	ctx, tenant, first, handler := newCronQueueFixture(t)
	second := snowflake.GenID()
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO sys_cron (id,tenant_id,name,invoke_target,cron_expression,misfire_policy,concurrent,status)
			VALUES($1,$2,'调度回归二',$3,'* * * * * *',1,false,1)`, second, tenant, handler)
		return err
	})
	const request = "cron-shared-request-0001"

	contenderErr, err := pgtest.ContendWithHeldLocks(ctx, func(txCtx context.Context, _ gdb.TX) error {
		return NewCronService().RunNow(txCtx, first, request)
	}, func() error {
		return NewCronService().RunNow(ctx, second, request)
	})

	if err != nil {
		t.Fatal(err)
	}
	if message, _ := inputerror.Message(contenderErr); message.Key != "cron.request_id_used" {
		t.Fatalf("running another task with a request id taken concurrently got %v, want cron.request_id_used", contenderErr)
	}
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		rows, err := tx.Ctx(ctx).GetAll(`SELECT task_id FROM sys_cron_log WHERE tenant_id=$1 AND request_id=$2`, tenant, "manual:"+request)
		if err == nil && (len(rows) != 1 || rows[0]["task_id"].Int64() != first) {
			return fmt.Errorf("request id has records %v, want only the first task's run", rows)
		}
		return err
	})
}

// 领取执行时记下是哪个 Server 节点在跑，节点详情靠它列出运行中的任务。
func TestCronClaimRecordsTheServerNodePostgres(t *testing.T) {
	ctx, tenant, id, _ := newCronQueueFixture(t)
	servernode.Set(servernode.Identity{NodeID: 0, InstanceID: "cron-claimer"})
	if err := NewCronService().RunNow(ctx, id, "cron-node-request-0001"); err != nil {
		t.Fatal(err)
	}
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		run, err := claimCronExecutionTx(ctx, tx, tenant)
		if err != nil || run.Id == 0 {
			return fmt.Errorf("claim = %+v, %v", run, err)
		}
		return nil
	})

	items, err := RunningOnNode(ctx, tenant, 0, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].TaskName != "调度回归" {
		t.Fatalf("running on node 0 = %+v", items)
	}
}
