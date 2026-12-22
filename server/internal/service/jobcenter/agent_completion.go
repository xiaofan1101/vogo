package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/utility/snowflake"
)

func (s *Service) completeAgentAttempt(ctx context.Context, tx gdb.TX, identity jobmodel.AgentIdentity, input jobmodel.AgentCompleteInput, finishedAt time.Time) error {
	var attempt entity.JobExecutionAttempt
	if err := optionalScanError(tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{Id: input.AttemptId, TenantId: identity.TenantId}).
		LockUpdate().Scan(&attempt)); err != nil {
		return err
	}
	if !attemptIdentityMatches(attempt, identity, input.ExecutionId, input.ShardId, input.LeaseToken) {
		return businessError("job.lease_invalid")
	}
	if isAgentTerminalStatus(attempt.Status) {
		if agentCompletionMatchesTerminal(attempt, input.Status) {
			return nil
		}
		return businessError("job.already_completed")
	}
	if attempt.LeaseExpiresAt == nil || !attempt.LeaseExpiresAt.After(gtime.Now()) {
		return businessError("job.lease_expired")
	}
	if attempt.Status != jobmodel.ExecutionStatusRunning && attempt.Status != jobmodel.ExecutionStatusCancelling {
		return businessError("job.not_completable")
	}
	if attempt.StartedAt != nil && finishedAt.Before(attempt.StartedAt.Time) {
		return inputError("job.finish_before_start")
	}
	var execution entity.JobExecution
	if err := optionalScanError(tx.Model(dao.JobExecution.Table()).Ctx(ctx).
		Where(do.JobExecution{Id: input.ExecutionId, TenantId: identity.TenantId, JobId: input.JobId}).
		LockUpdate().Scan(&execution)); err != nil {
		return err
	}
	if execution.Id == 0 {
		return businessError("job.execution_not_found")
	}
	retryCount := snapshotInt(execution.DefinitionSnapshot, "retryCount", 0)
	retryIntervalSeconds := snapshotInt(execution.DefinitionSnapshot, "retryIntervalSeconds", 0)
	input.Status, input.Retryable, input.Error = normalizeCompletionStatus(attempt.Status, attempt.ErrorMessage, input.Status, input.Retryable, input.Error)
	resultPayload := gjson.New(map[string]any{
		"output": input.Output, "outputTruncated": input.OutputTruncated, "exitCode": input.ExitCode,
	})
	finished := gtime.New(finishedAt)
	if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).
		Where(do.JobExecutionAttempt{Id: attempt.Id, TenantId: identity.TenantId, AgentId: identity.AgentRecordId, LeaseToken: input.LeaseToken}).
		Data(do.JobExecutionAttempt{Status: input.Status, ExitCode: input.ExitCode, Retryable: input.Retryable,
			Result: resultPayload, ErrorMessage: input.Error, FinishedAt: finished}).Update(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job_execution_attempt SET lease_expires_at=NULL,updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2 AND agent_id=$3 AND lease_token=$4`,
		identity.TenantId, attempt.Id, identity.AgentRecordId, input.LeaseToken); err != nil {
		return err
	}
	wasTimeoutCancellation := attempt.Status == jobmodel.ExecutionStatusCancelling && attempt.ErrorMessage == executionTimeoutError
	retry := input.Retryable && execution.CancelRequestedAt == nil &&
		(attempt.Status != jobmodel.ExecutionStatusCancelling || wasTimeoutCancellation) && ShouldRetry(attempt.AttemptNo, retryCount, input.Status)
	if retry {
		retryPreferredAgentID, err := s.selectRetryPreferredAgent(ctx, tx, identity.TenantId, execution, attempt.AgentId)
		if err != nil {
			return err
		}
		nextAttemptID := snowflake.GenID()
		availableAt := finishedAt.Add(time.Duration(retryIntervalSeconds) * time.Second)
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Data(do.JobExecutionAttempt{
			Id: nextAttemptID, TenantId: identity.TenantId, ExecutionId: attempt.ExecutionId, ShardId: attempt.ShardId,
			AttemptNo: attempt.AttemptNo + 1, RetryOf: attempt.Id, Status: jobmodel.ExecutionStatusQueued,
			AvailableAt: gtime.New(availableAt), LeaseToken: 0, Retryable: true, Result: gjson.New(map[string]any{}),
		}).Insert(); err != nil {
			return err
		}
		if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).
			Where(do.JobExecutionShard{Id: attempt.ShardId, TenantId: identity.TenantId}).Data(do.JobExecutionShard{
			Status: jobmodel.ExecutionStatusQueued, CurrentAttempt: attempt.AttemptNo + 1,
			PreferredAgentId: retryPreferredAgentID, AssignedAgentId: 0,
			Result: resultPayload, ErrorMessage: input.Error,
		}).Update(); err != nil {
			return err
		}
		_, err = tx.Model(dao.JobExecution.Table()).Ctx(ctx).
			Where(do.JobExecution{Id: execution.Id, TenantId: identity.TenantId}).Data(do.JobExecution{
			Status: jobmodel.ExecutionStatusQueued, ErrorMessage: input.Error,
		}).Update()
		return err
	}
	if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).
		Where(do.JobExecutionShard{Id: attempt.ShardId, TenantId: identity.TenantId}).Data(do.JobExecutionShard{
		Status: input.Status, Result: resultPayload, ErrorMessage: input.Error, FinishedAt: finished,
	}).Update(); err != nil {
		return err
	}
	_, _, err := s.finalizeTerminalExecution(ctx, tx, identity.TenantId, execution.Id, input.Error, finishedAt)
	return err
}

func agentCompletionMatchesTerminal(attempt entity.JobExecutionAttempt, submittedStatus string) bool {
	return attempt.Status == submittedStatus ||
		(attempt.Status == jobmodel.ExecutionStatusTimedOut &&
			attempt.ErrorMessage == executionTimeoutError &&
			submittedStatus == jobmodel.ExecutionStatusCancelled)
}

func aggregateExecution(ctx context.Context, tx gdb.TX, tenantID string, executionID int64, finishedAt time.Time) (string, bool, error) {
	type shardStatus struct {
		Status string `json:"status"`
		Count  int    `json:"count"`
	}
	var rows []shardStatus
	if err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Fields("status,COUNT(*) AS count").
		Where(do.JobExecutionShard{TenantId: tenantID, ExecutionId: executionID}).
		Group("status").Scan(&rows); err != nil {
		return "", false, err
	}
	var total, succeeded, failed, timedOut, cancelled, skipped, active, cancelling int
	for _, row := range rows {
		total += row.Count
		switch row.Status {
		case jobmodel.ExecutionStatusSucceeded:
			succeeded += row.Count
		case jobmodel.ExecutionStatusFailed:
			failed += row.Count
		case jobmodel.ExecutionStatusTimedOut:
			timedOut += row.Count
		case jobmodel.ExecutionStatusCancelled:
			cancelled += row.Count
		case jobmodel.ExecutionStatusSkipped:
			skipped += row.Count
		case jobmodel.ExecutionStatusCancelling:
			cancelling += row.Count
			active += row.Count
		default:
			active += row.Count
		}
	}
	if total == 0 {
		return "", false, errors.New("执行记录没有分片")
	}
	progress := (total - active) * 100 / total
	if active > 0 {
		status := jobmodel.ExecutionStatusRunning
		if cancelling > 0 {
			status = jobmodel.ExecutionStatusCancelling
		}
		_, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).
			Where(do.JobExecution{Id: executionID, TenantId: tenantID}).Data(do.JobExecution{
			Status: status, Progress: progress, SuccessShards: succeeded, FailedShards: failed + timedOut,
		}).Update()
		return status, false, err
	}
	status := jobmodel.ExecutionStatusSucceeded
	switch {
	case failed > 0:
		status = jobmodel.ExecutionStatusFailed
	case timedOut > 0:
		status = jobmodel.ExecutionStatusTimedOut
	case cancelled > 0:
		status = jobmodel.ExecutionStatusCancelled
	case skipped == total:
		status = jobmodel.ExecutionStatusSkipped
	}
	// 汇总只读取每片的状态、退出码和截断后的输出摘要，不把完整输出读进内存；完整结果按分片查看。
	shards, err := loadExecutionResultShardsTx(ctx, tx, tenantID, executionID)
	if err != nil {
		return "", false, err
	}
	executionResult := buildExecutionResult(shards)
	result, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).
		Where(do.JobExecution{Id: executionID, TenantId: tenantID}).
		WhereIn("status", []string{jobmodel.ExecutionStatusQueued, jobmodel.ExecutionStatusDispatching, jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}).
		Data(do.JobExecution{
			Status: status, Progress: 100, SuccessShards: succeeded, FailedShards: failed + timedOut,
			Result: executionResult, FinishedAt: gtime.New(finishedAt),
		}).Update()
	if err != nil {
		return "", false, err
	}
	affected, err := result.RowsAffected()
	return status, affected > 0, err
}

// dependencyCascadeBudget 是一次依赖级联剩余可尝试触发的子任务数。被 discard_later 跳过的子执行当场结算、
// 同步触发自己的子任务，整条级联经 ctx 共用同一份预算。
type dependencyCascadeBudget struct {
	remaining int
}

type dependencyCascadeBudgetKey struct{}

func withDependencyCascadeBudget(ctx context.Context) (context.Context, *dependencyCascadeBudget) {
	if budget, ok := ctx.Value(dependencyCascadeBudgetKey{}).(*dependencyCascadeBudget); ok {
		return ctx, budget
	}
	budget := &dependencyCascadeBudget{remaining: dependencyCascadeTriggerBudget}
	return context.WithValue(ctx, dependencyCascadeBudgetKey{}, budget), budget
}

func (s *Service) triggerDependentJobs(ctx context.Context, tx gdb.TX, tenantID string, parentJobID, parentExecutionID int64, parentStatus string) error {
	var dependencies []entity.JobDependency
	if err := tx.Model(dao.JobDependency.Table()).Ctx(ctx).
		Where(do.JobDependency{TenantId: tenantID, ParentJobId: parentJobID, Status: jobmodel.StatusEnabled}).
		Order("sort ASC,id ASC").Scan(&dependencies); err != nil {
		return err
	}
	ctx, budget := withDependencyCascadeBudget(ctx)
	for _, dependency := range dependencies {
		if !dependencyMatches(dependency.Condition, parentStatus) {
			continue
		}
		if budget.remaining <= 0 {
			g.Log().Warningf(ctx, "任务中心依赖级联已达触发上限 %d，剩余子任务已跳过 tenant=%s parentJob=%d parentExecution=%d",
				dependencyCascadeTriggerBudget, tenantID, parentJobID, parentExecutionID)
			return nil
		}
		budget.remaining--
		requestID := fmt.Sprintf("%d:%d", parentExecutionID, dependency.Id)
		if _, err := s.triggerJobTx(ctx, tx, tenantID, dependency.ChildJobId, "parent", requestID,
			map[string]any{"parentExecutionId": strconv.FormatInt(parentExecutionID, 10)}, parentExecutionID, 0, nil, true); err != nil {
			if isJobQuotaExceeded(err) {
				// 依赖触发是尽力而为的软上限：配额检查先于任何写入，跳过子任务不影响父执行的结算、取消和调度事务。
				// 配额是租户级的，超出后整条级联剩余的子任务同样会被拒绝，直接跳过，不再逐个做触发前查询。
				g.Log().Warningf(ctx, "任务中心依赖触发超出配额，已跳过本次级联剩余的子任务 tenant=%s parentJob=%d parentExecution=%d childJob=%d reason=%s",
					tenantID, parentJobID, parentExecutionID, dependency.ChildJobId, err.Error())
				budget.remaining = 0
				return nil
			}
			if errors.Is(err, errScriptDependentNotAllowed) {
				g.Log().Warningf(ctx, "任务中心依赖触发的来源没有脚本任务权限，已跳过脚本或命令类子任务 tenant=%s parentJob=%d parentExecution=%d childJob=%d",
					tenantID, parentJobID, parentExecutionID, dependency.ChildJobId)
				continue
			}
			if shouldIgnoreDependentTriggerError(err) {
				continue
			}
			return err
		}
	}
	return nil
}

func shouldIgnoreDependentTriggerError(err error) bool {
	return errors.Is(err, errJobUnavailable) || errors.Is(err, errRuntimeEnvironmentUnavailable) || errors.Is(err, errScriptDependentNotAllowed)
}

func dependencyMatches(condition, parentStatus string) bool {
	return condition == "completed" ||
		(condition == "success" && parentStatus == jobmodel.ExecutionStatusSucceeded) ||
		(condition == "failure" && (parentStatus == jobmodel.ExecutionStatusFailed || parentStatus == jobmodel.ExecutionStatusTimedOut))
}

// createAlertEvents 为命中规则的每个接收人写入一条待投递事件。载荷只含任务名、执行 ID、状态和时间，
// 不包含 Agent 上报的错误文本：该文本可能来自被调用的目标服务，不能经平台发件账户转发给接收人。
func createAlertEvents(ctx context.Context, tx gdb.TX, tenantID string, execution entity.JobExecution, eventType string, occurredAt time.Time) error {
	jobID, executionID := execution.JobId, execution.Id
	var rules []entity.JobAlertRule
	// 全局规则的 job_id 为 0（列为 NOT NULL DEFAULT 0），匹配本租户所有任务。
	if err := tx.Model(dao.JobAlertRule.Table()).Ctx(ctx).
		Where("tenant_id=? AND status=? AND job_id IN (0,?)", tenantID, jobmodel.StatusEnabled, jobID).
		Order("id ASC").Scan(&rules); err != nil {
		return err
	}
	if len(rules) == 0 {
		return nil
	}
	remaining, err := remainingAlertEventCapacityTx(ctx, tx, tenantID, currentAlertRuntimeConfig().MaxAttempts)
	if err != nil {
		return err
	}
	for _, rule := range rules {
		if !jsonArrayContains(rule.EventTypes, eventType) {
			continue
		}
		targets, targetsErr := alertRuleTargetsTx(ctx, tx, tenantID, rule, executionID)
		if targetsErr != nil {
			return targetsErr
		}
		for _, target := range targets {
			receiver := target.Receiver
			if remaining <= 0 {
				g.Log().Warningf(ctx, "任务中心待投递告警事件已达租户上限 %d，不再生成新事件 tenant=%s job=%d execution=%d",
					maxTenantPendingAlertEvents, tenantID, jobID, executionID)
				return nil
			}
			eventID := snowflake.GenID()
			encryptedReceiver, encryptErr := envelope.EncryptText(ctx, tenantID, eventID, PurposeAlertEventReceiver, receiver)
			if encryptErr != nil {
				return encryptErr
			}
			receiverFingerprint, fingerprintErr := AlertReceiverFingerprint(ctx, tenantID, rule.Id, rule.Channel, receiver)
			if fingerprintErr != nil {
				return fingerprintErr
			}
			dedupeKey := fmt.Sprintf("execution:%d:%s:rule:%d:receiver:%s", executionID, eventType, rule.Id, receiverFingerprint)
			payload := gjson.New(map[string]any{
				"executionId": strconv.FormatInt(executionID, 10), "jobName": execution.JobName, "status": eventType,
				"occurredAt": occurredAt.UTC().Format(time.RFC3339), "receiverFingerprint": receiverFingerprint, "receiverName": target.Name,
			}).MustToJson()
			result, err := tx.ExecContext(ctx, `
					INSERT INTO job_alert_event
						(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,payload,retry_count,scheduled_at)
					SELECT $1::bigint,$2::varchar,$3::bigint,$4::bigint,$5::bigint,$6::varchar,$7::varchar,$8::text,$9::varchar,
						'queued',$10::jsonb,0,$11::timestamptz
					WHERE $12::integer=0 OR NOT EXISTS (
						SELECT 1 FROM job_alert_event previous
						WHERE previous.tenant_id=$2 AND previous.rule_id=$3 AND previous.event_type=$6
						AND previous.channel=$7 AND previous.payload->>'receiverFingerprint'=$13
						AND previous.created_at >= $11::timestamptz-($12::integer*INTERVAL '1 second')
					)
					ON CONFLICT (tenant_id,dedupe_key,channel) DO NOTHING
			`, eventID, tenantID, rule.Id, jobID, executionID, eventType, rule.Channel, encryptedReceiver, dedupeKey,
				payload, occurredAt, rule.CooldownSeconds, receiverFingerprint)
			if err != nil {
				return err
			}
			inserted, err := result.RowsAffected()
			if err != nil {
				return err
			}
			remaining -= int(inserted)
		}
	}
	return nil
}

func normalizeCompletionStatus(attemptStatus, attemptError, submittedStatus string, retryable bool, submittedError string) (string, bool, string) {
	if attemptStatus == jobmodel.ExecutionStatusCancelling && attemptError == executionTimeoutError && submittedStatus == jobmodel.ExecutionStatusCancelled {
		return jobmodel.ExecutionStatusTimedOut, true, executionTimeoutError
	}
	return submittedStatus, retryable, submittedError
}
