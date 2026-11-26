package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// insertTaskAgentTx 写入一个在线的 Task Agent，最后心跳时间为 lastSeenAt，返回 Agent 记录 ID。
func insertTaskAgentTx(ctx context.Context, tx gdb.TX, environmentID int64, capabilities []string, lastSeenAt time.Time) (int64, error) {
	agentID := utility.GenID()
	_, err := dao.AgentNode.Ctx(ctx).TX(tx).Data(do.AgentNode{
		Id: agentID, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: environmentID, MachineId: fmt.Sprintf("r8j-machine-%d", agentID),
		AgentType: "task", AgentId: fmt.Sprintf("r8j-agent-%d", agentID), Name: "r8j-agent", TokenId: fmt.Sprintf("r8j-token-%d", agentID),
		SecretHash: fmt.Sprintf("%064d", agentID), Capabilities: gjson.New(capabilities), Labels: gjson.New(map[string]any{}),
		TotalSlots: 1, AvailableSlots: 0, Status: "online", LastSeenAt: gtime.New(lastSeenAt),
	}).Insert()
	return agentID, err
}

// 修复前排队超过 24 小时一律判失败：Agent 一直在线消费，只是被串行策略或并发上限挡住的排队也会被误判“无人认领”。
func TestStaleQueuedAttemptsExpireOnlyWithoutOnlineCapableAgentPostgres(t *testing.T) {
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
		output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if _, err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).
			Data(do.JobExecutionAttempt{AvailableAt: gtime.New(now.Add(-queuedAttemptExpiry - time.Minute))}).Update(); err != nil {
			return err
		}
		// 不具备 http 能力的在线 Agent 不能认领这次执行，不影响判定。
		if _, err = insertTaskAgentTx(ctx, tx, environment, []string{"shell"}, now); err != nil {
			return err
		}
		capable, err := insertTaskAgentTx(ctx, tx, environment, []string{"http"}, now)
		if err != nil {
			return err
		}
		readExecution := func() (entity.JobExecution, error) {
			var execution entity.JobExecution
			err := dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, Id: output.ExecutionId}).Scan(&execution)
			return execution, err
		}
		if err = JobCenter().expireStaleQueuedAttemptsTx(ctx, tx, consts.DefaultTenantId, now); err != nil {
			return err
		}
		execution, err := readExecution()
		if err != nil {
			return err
		}
		if execution.Status != jobmodel.ExecutionStatusQueued {
			return fmt.Errorf("an online capable agent can still claim the attempt, but the execution became %s: %q", execution.Status, execution.ErrorMessage)
		}
		heartbeatWindow := time.Duration(JobCenter().runtimeConfig().HeartbeatTimeoutSecond) * time.Second
		if _, err = dao.AgentNode.Ctx(ctx).TX(tx).Where(do.AgentNode{TenantId: consts.DefaultTenantId, Id: capable}).
			Data(do.AgentNode{LastSeenAt: gtime.New(now.Add(-heartbeatWindow - time.Second))}).Update(); err != nil {
			return err
		}
		if err = JobCenter().expireStaleQueuedAttemptsTx(ctx, tx, consts.DefaultTenantId, now); err != nil {
			return err
		}
		if execution, err = readExecution(); err != nil {
			return err
		}
		if execution.Status != jobmodel.ExecutionStatusFailed || execution.ErrorMessage != queuedAttemptExpiredReason {
			return fmt.Errorf("without an online capable agent the execution must fail with the expiry reason, got %s %q", execution.Status, execution.ErrorMessage)
		}
		return nil
	})
}
