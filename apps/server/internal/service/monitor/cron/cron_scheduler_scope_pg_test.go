package cron

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
)

// 定时任务只属于平台：调度器每秒只处理平台租户，不再逐个扫描所有租户。
func TestCronSchedulerOnlyTicksPlatformTenantPostgres(t *testing.T) {
	ctx, tenant, id, handler := newCronQueueFixture(t)
	due := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, `UPDATE sys_cron SET next_trigger_at=$3 WHERE tenant_id=$1 AND id=$2`, tenant, id, due)
		return err
	})
	restorePlatformCronTriggers(t, ctx)
	engine := &CronEngineService{registry: map[string]CronFunc{handler: func(context.Context) error { return nil }}}

	engine.schedulerTick(ctx)

	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		queued, err := tx.Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_cron_log WHERE tenant_id=$1 AND task_id=$2`, tenant, id).Value()
		if err != nil {
			return err
		}
		next, err := tx.Ctx(ctx).Raw(`SELECT next_trigger_at FROM sys_cron WHERE tenant_id=$1 AND id=$2`, tenant, id).Value()
		if err != nil {
			return err
		}
		if queued.Int() != 0 || !next.GTime().Time.Equal(due) {
			t.Fatalf("the scheduler must not scan ordinary tenants: executions=%d next_trigger_at=%v", queued.Int(), next)
		}
		return nil
	})
}

// 调度平台租户时，测试注册表里没有内置处理器，内置任务会被推迟；测试结束后还原触发时间。
func restorePlatformCronTriggers(t *testing.T, ctx context.Context) {
	t.Helper()
	var triggers []struct {
		Id            int64
		NextTriggerAt *time.Time
	}
	cronFixtureTx(t, ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		return tx.Ctx(ctx).Raw(`SELECT id, next_trigger_at FROM sys_cron WHERE tenant_id=$1`, consts.DefaultTenantId).Scan(&triggers)
	})
	t.Cleanup(func() {
		cronFixtureTx(t, ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
			for _, trigger := range triggers {
				if _, err := tx.ExecContext(ctx, `UPDATE sys_cron SET next_trigger_at=$3 WHERE tenant_id=$1 AND id=$2`, consts.DefaultTenantId, trigger.Id, trigger.NextTriggerAt); err != nil {
					return err
				}
			}
			return nil
		})
	})
}
