package jobcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// pendingAlertEventsTx 统计租户待投递的告警事件：排队中、发送中，以及失败但还会重试的。
func pendingAlertEventsTx(ctx context.Context, tx gdb.TX) (int, error) {
	value, err := tx.GetValue(`SELECT count(*) FROM job_alert_event WHERE tenant_id=$1 AND deleted_at IS NULL
		AND (status IN ('queued','sending') OR (status='failed' AND retry_count < $2))`, consts.DefaultTenantId, defaultAlertRuntimeConfig().MaxAttempts)
	return value.Int(), err
}

// 修复前待投递的告警事件没有上限：100 条规则 × 20 个接收人，一次失败就能写入 2000 条，Webhook 没有发送额度，积压无限增长。
func TestAlertEventGenerationStopsAtTheTenantPendingCapPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		if _, err = JobCenter().AlertRuleSave(ctx, jobmodel.AlertRuleSaveInput{
			Name: "r18 backlog", JobId: job, EventTypes: []string{"failed"}, Channel: alertChannelInbox,
			Receivers: []string{fmt.Sprint(f.User), fmt.Sprint(f.Actor)}, CooldownSeconds: minAlertCooldownSeconds, Enabled: true,
		}); err != nil {
			return err
		}
		pending, err := pendingAlertEventsTx(ctx, tx)
		if err != nil {
			return err
		}
		// 把待投递事件填到只差 1 条到上限。
		if _, err = tx.ExecContext(ctx, `INSERT INTO job_alert_event
			(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,payload,scheduled_at)
			SELECT $1::bigint+g,'default',1,1,1,'failed','webhook','encrypted','r18-backlog:'||($1::bigint+g),'queued','{}'::jsonb,NOW()
			FROM generate_series(1,$2::int) g`, utility.GenID()+1<<40, maxTenantPendingAlertEvents-1-pending); err != nil {
			return err
		}
		output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		if err = failExecutionTx(ctx, tx, output.ExecutionId); err != nil {
			return err
		}
		created, err := dao.JobAlertEvent.Ctx(ctx).TX(tx).Where(do.JobAlertEvent{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).Count()
		if err != nil {
			return err
		}
		if created != 1 {
			return fmt.Errorf("only one event fits under the pending cap, %d were created", created)
		}
		return nil
	})
}
