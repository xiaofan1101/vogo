package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// insertQueuedScriptExecutionTx 写入一个按旧快照仍是 shell 处理器、正在排队的执行（单分片）。
func insertQueuedScriptExecutionTx(ctx context.Context, tx gdb.TX, environmentID, jobID int64) (int64, int64, error) {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return 0, 0, err
	}
	params, err := jobpayload.EncryptJSONObject(key, consts.DefaultTenantId, jobID, jobpayload.PurposeExecutionHandlerParams, map[string]any{"script": "echo old"})
	if err != nil {
		return 0, 0, err
	}
	executionID, shardID, attemptID := utility.GenID(), utility.GenID(), utility.GenID()
	snapshot := map[string]any{"id": jobID, "handlerType": "shell", "handlerParams": params, "agentSelector": map[string]any{}, "maxConcurrency": 1}
	if _, err = dao.JobExecution.Ctx(ctx).TX(tx).Data(do.JobExecution{
		Id: executionID, TenantId: consts.DefaultTenantId, JobId: jobID, RuntimeEnvironmentId: environmentID,
		JobCode: "r7e-script", JobName: "r7e-script", TriggerType: "manual", TriggerKey: fmt.Sprintf("manual:%d:r7e", executionID),
		Status: jobmodel.ExecutionStatusQueued, DefinitionSnapshot: gjson.New(snapshot), TriggerParams: gjson.New(map[string]any{}),
		Result: gjson.New(map[string]any{}), TotalShards: 1,
	}).Insert(); err != nil {
		return 0, 0, err
	}
	if _, err = dao.JobExecutionShard.Ctx(ctx).TX(tx).Data(do.JobExecutionShard{
		Id: shardID, TenantId: consts.DefaultTenantId, ExecutionId: executionID, ShardIndex: 0, ShardTotal: 1,
		Status: jobmodel.ExecutionStatusQueued, CurrentAttempt: 1,
	}).Insert(); err != nil {
		return 0, 0, err
	}
	_, err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Data(do.JobExecutionAttempt{
		Id: attemptID, TenantId: consts.DefaultTenantId, ExecutionId: executionID, ShardId: shardID, AttemptNo: 1,
		Status: jobmodel.ExecutionStatusQueued, AvailableAt: gtime.Now().Add(-1), LeaseToken: 0, Retryable: true,
		Result: gjson.New(map[string]any{}),
	}).Insert()
	return executionID, attemptID, err
}

// 修复前派发不看当前受信执行配置：关闭受信执行后，已排队或按旧快照重试的脚本尝试仍会派发给 Agent。
func TestClaimCancelsQueuedScriptAttemptAfterTrustedExecutionDisabledPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		agentID := utility.GenID()
		identity := jobmodel.AgentIdentity{
			TenantId: consts.DefaultTenantId, AgentRecordId: agentID, AgentId: fmt.Sprintf("r7e-agent-%d", agentID),
			RuntimeEnvironmentId: environment, EnvironmentCode: fmt.Sprintf("r7e-env-%d", environment), Status: "online",
		}
		if _, err = dao.AgentNode.Ctx(ctx).TX(tx).Data(do.AgentNode{
			Id: agentID, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: environment, MachineId: fmt.Sprintf("r7e-machine-%d", agentID),
			AgentType: "task", AgentId: identity.AgentId, Name: identity.AgentId, TokenId: fmt.Sprintf("r7e-token-%d", agentID),
			SecretHash: fmt.Sprintf("%064d", agentID), Capabilities: gjson.New([]string{"shell", "http"}), Labels: gjson.New(map[string]any{}),
			TotalSlots: 4, AvailableSlots: 4, Status: "online",
		}).Insert(); err != nil {
			return err
		}
		executionID, attemptID, err := insertQueuedScriptExecutionTx(ctx, tx, environment, utility.GenID())
		if err != nil {
			return err
		}
		assignments, err := JobCenter().claimAgentAssignments(ctx, tx, identity, []string{"shell", "http"}, 4)
		if err != nil {
			return err
		}
		if len(assignments) != 0 {
			return fmt.Errorf("a script attempt was dispatched to an untrusted environment: %#v", assignments)
		}
		var attempt entity.JobExecutionAttempt
		if err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, Id: attemptID}).Scan(&attempt); err != nil {
			return err
		}
		if attempt.Status != jobmodel.ExecutionStatusCancelled || attempt.ErrorMessage != untrustedExecutionCancelReason {
			return fmt.Errorf("untrusted script attempt = %s %q, want cancelled with reason", attempt.Status, attempt.ErrorMessage)
		}
		status, err := dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, Id: executionID}).Fields("status").Value()
		if err != nil {
			return err
		}
		if status.String() != jobmodel.ExecutionStatusCancelled {
			return fmt.Errorf("execution status = %s, want cancelled", status.String())
		}
		return nil
	})
}

// 修复前关闭受信执行只统计任务定义：任务改成 HTTP 后，按旧快照排队的脚本执行不会阻止关闭。
func TestDisablingTrustedExecutionRejectsUnfinishedScriptExecutionsPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, true)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		if _, _, err = insertQueuedScriptExecutionTx(ctx, tx, environment, job); err != nil {
			return err
		}
		configuration, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Where(do.AgentConfiguration{TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: environment, AgentType: "task"}).Fields("id").Value()
		if err != nil {
			return err
		}
		input := jobmodel.TaskAgentConfigurationSaveInput{
			Id: configuration.Int64(), RouteStrategy: "round_robin", BlockStrategy: "serial", MaxConcurrency: 100,
			TrustedExecution: false, Settings: map[string]any{},
		}
		if err = JobCenter().TaskAgentConfigurationSave(ctx, input); err == nil {
			return errors.New("trusted execution was disabled while a script execution was still queued")
		}
		return nil
	})
}
