package jobcenter

import (
	"context"
	"errors"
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
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertTaskAgentTx 写入一个在线的 Task Agent，最后心跳时间为 lastSeenAt，返回 Agent 记录 ID。
func insertTaskAgentTx(ctx context.Context, tx gdb.TX, environmentID int64, capabilities []string, lastSeenAt time.Time) (int64, error) {
	agentID := snowflake.GenID()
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
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		output, err := Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if _, err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).
			Data(do.JobExecutionAttempt{AvailableAt: gtime.New(now.Add(-queuedAttemptExpiry - time.Minute))}).Update(); err != nil {
			return err
		}
		// 不具备 http 能力的在线 Agent 不能认领这次执行，不影响判定。
		if _, err = insertTaskAgentTx(ctx, tx, environment, []string{"python"}, now); err != nil {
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
		if err = Default().expireStaleQueuedAttemptsTx(ctx, tx, consts.DefaultTenantId, now); err != nil {
			return err
		}
		execution, err := readExecution()
		if err != nil {
			return err
		}
		if execution.Status != jobmodel.ExecutionStatusQueued {
			return fmt.Errorf("an online capable agent can still claim the attempt, but the execution became %s: %q", execution.Status, execution.ErrorMessage)
		}
		heartbeatWindow := time.Duration(Default().runtimeConfig().HeartbeatTimeoutSecond) * time.Second
		if _, err = dao.AgentNode.Ctx(ctx).TX(tx).Where(do.AgentNode{TenantId: consts.DefaultTenantId, Id: capable}).
			Data(do.AgentNode{LastSeenAt: gtime.New(now.Add(-heartbeatWindow - time.Second))}).Update(); err != nil {
			return err
		}
		if err = Default().expireStaleQueuedAttemptsTx(ctx, tx, consts.DefaultTenantId, now); err != nil {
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

// 修复前排队超时只看有没有在线且能力匹配的 Agent：环境的 Task Agent 配置停用后认领一律返回空，
// 这些尝试却永远不过期，持续占用租户的执行与分片配额。
func TestStaleQueuedAttemptsExpireWhenTaskConfigurationDisabledPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		output, err := Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if _, err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).
			Data(do.JobExecutionAttempt{AvailableAt: gtime.New(now.Add(-queuedAttemptExpiry - time.Minute))}).Update(); err != nil {
			return err
		}
		if _, err = insertTaskAgentTx(ctx, tx, environment, []string{"http"}, now); err != nil {
			return err
		}
		if _, err = dao.AgentConfiguration.Ctx(ctx).TX(tx).Where(do.AgentConfiguration{TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: environment}).
			Data(do.AgentConfiguration{Status: jobmodel.StatusDisabled}).Update(); err != nil {
			return err
		}
		if err = Default().expireStaleQueuedAttemptsTx(ctx, tx, consts.DefaultTenantId, now); err != nil {
			return err
		}
		var execution entity.JobExecution
		if err = dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, Id: output.ExecutionId}).Scan(&execution); err != nil {
			return err
		}
		if execution.Status != jobmodel.ExecutionStatusFailed || execution.ErrorMessage != queuedAttemptExpiredReason {
			return fmt.Errorf("an attempt no agent can claim must expire, got %s %q", execution.Status, execution.ErrorMessage)
		}
		return nil
	})
}

// 认领与排队超时共用“可认领”的定义：配置启用、在线且能力匹配的 Agent 能领到排队的尝试；
// 心跳超时（尚未被调度扫描标记离线）的 Agent 不再领取新尝试，与排队超时把它视为离线一致。
func TestClaimUsesSharedClaimableDefinitionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		output, err := Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		// 认领按 available_at<=NOW() 过滤，NOW() 是夹具事务的开始时间，把尝试的可领取时间提前到事务开始之前。
		if _, err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).
			Data(do.JobExecutionAttempt{AvailableAt: gtime.New(now.Add(-time.Hour))}).Update(); err != nil {
			return err
		}
		heartbeatWindow := time.Duration(Default().runtimeConfig().HeartbeatTimeoutSecond) * time.Second
		agentID, err := insertTaskAgentTx(ctx, tx, environment, []string{"http"}, now.Add(-heartbeatWindow-time.Second))
		if err != nil {
			return err
		}
		if _, err = dao.AgentNode.Ctx(ctx).TX(tx).Where(do.AgentNode{TenantId: consts.DefaultTenantId, Id: agentID}).
			Data(do.AgentNode{AvailableSlots: 1}).Update(); err != nil {
			return err
		}
		identity := jobmodel.AgentIdentity{
			TenantId: consts.DefaultTenantId, AgentRecordId: agentID, AgentId: fmt.Sprintf("r8j-agent-%d", agentID),
			RuntimeEnvironmentId: environment, EnvironmentCode: fmt.Sprintf("r7e-env-%d", environment), Status: "online",
		}
		assignments, err := Default().claimAgentAssignments(ctx, tx, identity, []string{"http"}, 1)
		if err != nil {
			return err
		}
		if len(assignments) != 0 {
			return errors.New("an agent whose heartbeat timed out claimed a new attempt")
		}
		if _, err = dao.AgentNode.Ctx(ctx).TX(tx).Where(do.AgentNode{TenantId: consts.DefaultTenantId, Id: agentID}).
			Data(do.AgentNode{LastSeenAt: gtime.New(now)}).Update(); err != nil {
			return err
		}
		if assignments, err = Default().claimAgentAssignments(ctx, tx, identity, []string{"http"}, 1); err != nil {
			return err
		}
		if len(assignments) != 1 {
			return fmt.Errorf("an online capable agent claimed %d attempts, want 1", len(assignments))
		}
		return nil
	})
}

func TestJobAgentPreviewMatchesClaimableNodesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		for _, age := range []time.Duration{0, time.Hour * 48} {
			if _, err = insertTaskAgentTx(ctx, tx, env, []string{"http"}, time.Now().Add(-age)); err != nil {
				return err
			}
		}
		input := jobmodel.AgentMatchInput{EnvironmentId: env, HandlerType: "http"}
		count, err := Default().MatchAgents(ctx, input)
		if err != nil {
			return err
		}
		if count != 1 {
			t.Fatalf("期望 1 台在线节点，实际 %d", count)
		}
		input.AgentSelector = map[string]string{"region": "no-match"}
		count, err = Default().MatchAgents(ctx, input)
		if err != nil {
			return err
		}
		if count != 0 {
			t.Fatalf("没有匹配标签的节点，实际 %d", count)
		}
		return nil
	})
}
