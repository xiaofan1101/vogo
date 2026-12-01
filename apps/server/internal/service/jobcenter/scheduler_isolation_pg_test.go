package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
)

// 修复前一个到期任务调度出错（例如处理器参数无法解密）就让整个租户的调度事务回滚：同租户其他到期任务、
// 超时标记和租约回收都不执行，下一轮它还排在最前，调度永久卡住。现在只回滚出错的任务，并按它自己的周期推迟到下一次。
func TestOneBrokenScheduledJobDoesNotStopTheTenantSchedulerPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		var jobs [2]int64
		for index := range jobs {
			if jobs[index], err = insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", Misfire: "fire_once"}); err != nil {
				return err
			}
			// 损坏的任务排在前面先被调度。
			if _, err = tx.ExecContext(ctx, `UPDATE job_definition SET schedule_type='fixed_interval',interval_seconds=60,
				next_trigger_at=NOW()-($3*INTERVAL '1 minute') WHERE tenant_id=$1 AND id=$2`, consts.DefaultTenantId, jobs[index], 2-index); err != nil {
				return err
			}
		}
		broken, healthy := jobs[0], jobs[1]
		if _, err = tx.ExecContext(ctx, `UPDATE job_definition SET handler_params='{"broken":true}'::jsonb WHERE tenant_id=$1 AND id=$2`, consts.DefaultTenantId, broken); err != nil {
			return err
		}
		now := time.Now()
		if err = JobCenter().scheduleDueJobsTx(ctx, tx, consts.DefaultTenantId, now); err != nil {
			return fmt.Errorf("one broken job must not fail the tenant's scheduling: %w", err)
		}
		if err = expectExecutionCountTx(ctx, tx, healthy, 1, "the healthy job must still be scheduled"); err != nil {
			return err
		}
		next, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: broken}).Fields("next_trigger_at").Value()
		if err != nil {
			return err
		}
		if next.IsNil() || !next.Time().After(now) {
			return fmt.Errorf("the broken job must be pushed to its next trigger after now, got %v", next)
		}
		return nil
	})
}
