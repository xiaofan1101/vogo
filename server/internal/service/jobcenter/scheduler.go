package jobcenter

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/clusterevent"
	"vogo/internal/library/observability"
	"vogo/internal/library/safelog"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
)

// 系统写进执行、分片和尝试 error_message 的原因存 job 领域的编码，读出时按查看人的语言渲染（见 executionErrorText）；
// 同一列还存 Agent 上报的错误和管理员填写的取消原因，这些没有登记，按原样显示。
const (
	executionTimeoutError   = "job.reason_execution_timeout"
	agentLeaseExpiredReason = "job.reason_agent_lease_expired"
)

// Start 启动调度、告警投递和历史数据清理三个循环；多台服务器同时运行也安全：到期任务和过期租约按租户加行锁领取。
// 运行参数每次用到时读后台配置的当前值（见 runtime_config.go），改了不用重启。
func (s *Service) Start(ctx context.Context) {
	s.startOnce.Do(func() {
		close(s.started)
		go s.schedulerLoop(ctx)
		go s.alertDispatchLoop(ctx)
		go s.maintenanceLoop(ctx)
		go clusterevent.Subscribe(ctx, executionLogChannel, s.handleExecutionLogEvent)
		go s.agentWakePublishLoop(ctx)
		go clusterevent.Subscribe(ctx, agentWakeChannel, s.handleAgentWakeEvent)
	})
}

func (s *Service) schedulerLoop(ctx context.Context) {
	runPeriodically(ctx, systemconfig.JobSchedulerIntervalMsKey, time.Millisecond, func() {
		if err := s.schedulerTick(ctx); err != nil && ctx.Err() == nil {
			g.Log().Errorf(ctx, "任务中心调度扫描失败 error=%s", safelog.DiagnosticError(err))
		}
	})
}

func (s *Service) alertDispatchLoop(ctx context.Context) {
	runPeriodically(ctx, systemconfig.JobSchedulerIntervalMsKey, time.Millisecond, func() {
		if err := s.dispatchAlertEvents(ctx); err != nil && ctx.Err() == nil {
			g.Log().Errorf(ctx, "任务中心告警投递扫描失败 error=%s", safelog.DiagnosticError(err))
		}
	})
}

func (s *Service) schedulerTick(ctx context.Context) error {
	config := s.runtimeConfig()
	return s.forEachTenant(ctx, func(tenantCtx context.Context, tx gdb.TX, tenantID string) error {
		if err := s.scheduleDueJobsTx(tenantCtx, tx, tenantID, time.Now()); err != nil {
			return err
		}
		if err := s.markTimedOutExecutionsTx(tenantCtx, tx, tenantID); err != nil {
			return err
		}
		if err := s.recoverExpiredAttemptsTx(tenantCtx, tx, tenantID, time.Now()); err != nil {
			return err
		}
		if err := s.expireStaleQueuedAttemptsTx(tenantCtx, tx, tenantID, time.Now().UTC()); err != nil {
			return err
		}
		// 排空中的节点进程退出后也按心跳超时改成离线；管理员要求的排空记在 drain_requested 里，重新接入时照样恢复成排空中。
		_, err := tx.ExecContext(tenantCtx, `UPDATE agent_node SET status='offline',available_slots=0,updated_at=NOW()
			WHERE tenant_id=$1 AND status IN ('online','draining') AND last_seen_at < NOW()-($2*INTERVAL '1 second') AND deleted_at IS NULL`,
			tenantID, config.HeartbeatTimeoutSecond)
		return err
	})
}

type dueJobRow struct {
	Id              int64       `json:"id"`
	TenantId        string      `json:"tenant_id"`
	ScheduleType    string      `json:"schedule_type"`
	CronExpression  string      `json:"cron_expression"`
	IntervalSeconds int64       `json:"interval_seconds"`
	Timezone        string      `json:"timezone"`
	MisfirePolicy   string      `json:"misfire_policy"`
	NextTriggerAt   *gtime.Time `json:"next_trigger_at"`
}

func buildLockDueJobsSQL() string {
	return `
		SELECT id,tenant_id,schedule_type,cron_expression,interval_seconds,timezone,misfire_policy,next_trigger_at
		  FROM job_definition
		 WHERE status='enabled'
		   AND schedule_type<>'none'
		   AND next_trigger_at IS NOT NULL
		   AND next_trigger_at<=NOW()
		   AND deleted_at IS NULL
		 ORDER BY next_trigger_at ASC,id ASC
		 FOR UPDATE SKIP LOCKED
		 LIMIT $1
	`
}

func shouldSkipScheduledTriggerError(err error) bool {
	return shouldIgnoreDependentTriggerError(err)
}

func shouldAdvanceScheduledJob(quarantined bool, scheduleType string, dueCount int) bool {
	return !quarantined && (scheduleType != jobmodel.ScheduleTypeFixedDelay || dueCount == 0)
}

// schedulerTenantBudget 记录单个租户在本轮调度中已用的时间和新建执行数。
type schedulerTenantBudget struct {
	startedAt time.Time
	created   int
}

func (b schedulerTenantBudget) exhausted(now time.Time) bool {
	return b.created >= schedulerTenantExecutionBudget || now.Sub(b.startedAt) >= schedulerTenantTimeBudget
}

func (s *Service) scheduleDueJobsTx(ctx context.Context, tx gdb.TX, tenantID string, now time.Time) error {
	config := s.runtimeConfig()
	// 配额锁必须先于锁定到期任务行，见 lockTenantJobQuotaTx。
	if err := lockTenantJobQuotaTx(ctx, tx, tenantID); err != nil {
		return err
	}
	var jobs []dueJobRow
	if err := tx.Ctx(ctx).GetScan(&jobs, buildLockDueJobsSQL(), config.SchedulerBatchSize); err != nil {
		return err
	}
	budget := schedulerTenantBudget{startedAt: time.Now()}
	for index, job := range jobs {
		if job.TenantId != tenantID || job.NextTriggerAt == nil {
			continue
		}
		if budget.exhausted(time.Now()) {
			// 只标记本轮已锁定的行，同一批次再次延期时不反复写入。
			if err := markDeferredJobsTx(ctx, tx, tenantID, jobs[index:]); err != nil {
				return err
			}
			observability.RecordJobScheduleDeferred(len(jobs) - index)
			g.Log().Warningf(ctx, "任务中心租户调度预算已用尽，剩余到期任务留到下一轮 tenant=%s created=%d deferred=%d",
				tenantID, budget.created, len(jobs)-index)
			break
		}
		observability.ObserveJobScheduleDelay(time.Since(job.NextTriggerAt.Time))
		// 每个到期任务在自己的保存点里调度：出错只回滚这个任务，记下原始错误并推迟到它的下一次触发，不回滚整个租户。
		if err := tx.Transaction(ctx, func(jobCtx context.Context, jobTx gdb.TX) error {
			return s.scheduleDueJobTx(jobCtx, jobTx, tenantID, job, now, config, &budget)
		}); err != nil {
			if skipErr := skipFailedScheduledJobTx(ctx, tx, tenantID, job, now, err); skipErr != nil {
				return skipErr
			}
		}
	}
	return nil
}

func markDeferredJobsTx(ctx context.Context, tx gdb.TX, tenantID string, jobs []dueJobRow) error {
	ids := make([]int64, 0, len(jobs))
	for _, job := range jobs {
		if job.TenantId == tenantID && job.NextTriggerAt != nil {
			ids = append(ids, job.Id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Model(dao.JobDefinition.Table()).Ctx(ctx).Where("tenant_id", tenantID).WhereIn("id", ids).
		Where("(schedule_issue <> 'deferred' OR schedule_issue_at IS DISTINCT FROM next_trigger_at)").
		Data("schedule_issue", "deferred", "schedule_issue_at", gdb.Raw("next_trigger_at")).Update()
	return err
}

// scheduleDueJobTx 按调度计划触发一个到期任务并推进它的下次触发时间。
func (s *Service) scheduleDueJobTx(ctx context.Context, tx gdb.TX, tenantID string, job dueJobRow, now time.Time, config runtimeConfig, budget *schedulerTenantBudget) error {
	spec := ScheduleSpec{Type: job.ScheduleType, CronExpression: job.CronExpression, IntervalSeconds: job.IntervalSeconds, Timezone: job.Timezone}
	due, next, err := PlanScheduledTick(spec, job.MisfirePolicy, job.NextTriggerAt.Time, now, config.MisfireGrace, config.MisfireCatchUpLimit)
	if err != nil {
		return err
	}
	if job.ScheduleType == jobmodel.ScheduleTypeFixedDelay && len(due) > 1 {
		due = due[:1]
	}
	// 计划推进与诊断同一事务提交。成功触发会覆盖旧问题，手动执行不影响自动计划。
	issue := ""
	var issueAt *time.Time
	if len(due) == 0 && !job.NextTriggerAt.Time.After(now) {
		issue, issueAt = "misfire", &job.NextTriggerAt.Time
	}
	if job.ScheduleType == jobmodel.ScheduleTypeFixedDelay && len(due) > 0 {
		if _, err = tx.ExecContext(ctx, `UPDATE job_definition SET next_trigger_at=NULL,schedule_issue='',schedule_issue_at=NULL,updated_at=NOW()
			WHERE tenant_id=$1 AND id=$2`, tenantID, job.Id); err != nil {
			return err
		}
	}
	quarantined, triggered := false, 0
	for index, scheduledAt := range due {
		requestID := schedulerRequestID(job.Id, scheduledAt)
		if _, err = s.triggerJobTx(ctx, tx, tenantID, job.Id, job.ScheduleType, requestID, map[string]any{}, 0, 0, &scheduledAt, true); err != nil {
			if isJobQuotaExceeded(err) {
				issue, issueAt = "quota", &scheduledAt
				observability.RecordJobQuotaSkipped(len(due) - index)
				// 配额是租户级的瞬时状态，跳过本次（及本轮剩余补跑）而不隔离任务。
				g.Log().Warningf(ctx, "任务中心调度触发超出配额，已跳过 tenant=%s job=%d scheduledAt=%s reason=%s",
					tenantID, job.Id, scheduledAt.UTC().Format(time.RFC3339), err.Error())
				break
			}
			if shouldSkipScheduledTriggerError(err) {
				if _, quarantineErr := tx.ExecContext(ctx, `UPDATE job_definition
					SET next_trigger_at=NULL,status='disabled',schedule_issue='unavailable',schedule_issue_at=$3,updated_at=NOW()
                    WHERE tenant_id=$1 AND id=$2`, tenantID, job.Id, scheduledAt); quarantineErr != nil {
					return quarantineErr
				}
				quarantined = true
				break
			}
			return err
		}
		triggered++
		budget.created++
	}
	// 固定延时任务没有成功触发（例如超出配额）时没有执行会在结束后回填下次时间，这里按计划推进。
	if shouldAdvanceScheduledJob(quarantined, job.ScheduleType, triggered) {
		_, err = tx.ExecContext(ctx, `UPDATE job_definition SET next_trigger_at=$3,schedule_issue=$4,schedule_issue_at=$5,updated_at=NOW()
            WHERE tenant_id=$1 AND id=$2`, tenantID, job.Id, next, issue, issueAt)
		if err != nil {
			return err
		}
	}
	return nil
}

// skipFailedScheduledJobTx 处理单个任务调度出错：记录原始错误，把下次触发推到当前时间之后，按它自己的周期再试；
// 连下次触发时间都算不出来时清空下次触发时间，停止调度它，等编辑或重新启用时重新计算。
func skipFailedScheduledJobTx(ctx context.Context, tx gdb.TX, tenantID string, job dueJobRow, now time.Time, cause error) error {
	g.Log().Errorf(ctx, "任务中心调度单个任务失败，已跳过本次触发 tenant=%s job=%d error=%s", tenantID, job.Id, safelog.DiagnosticError(cause))
	spec := ScheduleSpec{Type: job.ScheduleType, CronExpression: job.CronExpression, IntervalSeconds: job.IntervalSeconds, Timezone: job.Timezone}
	var next any
	if value, err := NextScheduledAt(spec, now); err == nil && !value.IsZero() {
		next = value
	}
	_, err := tx.ExecContext(ctx, `UPDATE job_definition SET next_trigger_at=$3,schedule_issue='error',schedule_issue_at=$4,updated_at=NOW()
        WHERE tenant_id=$1 AND id=$2`, tenantID, job.Id, next, job.NextTriggerAt)
	return err
}

func (s *Service) markTimedOutExecutionsTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	result, err := tx.ExecContext(ctx, `UPDATE job_execution_attempt a
		SET status='cancelling',error_message=$2,updated_at=NOW()
		FROM job_execution e
		WHERE a.tenant_id=$1 AND e.tenant_id=a.tenant_id AND e.id=a.execution_id
		AND e.timeout_at<=NOW() AND e.status IN ('dispatching','running')
		AND a.status IN ('dispatching','running')`, tenantID, executionTimeoutError)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected > 0 {
		s.notifyAgents(ctx, commandTopic(tenantID))
	}
	_, err = tx.ExecContext(ctx, `UPDATE job_execution SET status='cancelling',error_message=$2,updated_at=NOW()
		WHERE tenant_id=$1 AND timeout_at<=NOW() AND status IN ('dispatching','running')`, tenantID, executionTimeoutError)
	return err
}

func (s *Service) recoverExpiredAttemptsTx(ctx context.Context, tx gdb.TX, tenantID string, finishedAt time.Time) error {
	batchSize := s.runtimeConfig().SchedulerBatchSize
	var attempts []entity.JobExecutionAttempt
	if err := tx.Ctx(ctx).GetScan(&attempts, `SELECT * FROM job_execution_attempt
		WHERE tenant_id=$1 AND status IN ('dispatching','running','cancelling')
		AND lease_expires_at<=NOW()
		ORDER BY lease_expires_at,id FOR UPDATE SKIP LOCKED LIMIT $2`, tenantID, batchSize); err != nil {
		return err
	}
	for _, attempt := range attempts {
		if err := s.recoverExpiredAttemptTx(ctx, tx, tenantID, attempt, finishedAt); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) recoverExpiredAttemptTx(ctx context.Context, tx gdb.TX, tenantID string, attempt entity.JobExecutionAttempt, finishedAt time.Time) error {
	terminalStatus, retryable := jobmodel.ExecutionStatusTimedOut, true
	if attempt.Status == jobmodel.ExecutionStatusCancelling && attempt.ErrorMessage != executionTimeoutError {
		terminalStatus, retryable = jobmodel.ExecutionStatusCancelled, false
	}
	finished := gtime.New(finishedAt)
	if _, err := tx.ExecContext(ctx, `UPDATE job_execution_attempt SET status=$3,retryable=$4,finished_at=$5,
		lease_expires_at=NULL,error_message=CASE WHEN error_message='' THEN $6::text ELSE error_message END,updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`, tenantID, attempt.Id, terminalStatus, retryable, finishedAt, agentLeaseExpiredReason); err != nil {
		return err
	}
	var execution entity.JobExecution
	if err := optionalScanError(tx.Model(dao.JobExecution.Table()).Ctx(ctx).Where(do.JobExecution{Id: attempt.ExecutionId, TenantId: tenantID}).LockUpdate().Scan(&execution)); err != nil {
		return err
	}
	if execution.Id == 0 {
		return nil
	}
	// 回收后空出并发名额，或排进一次重试。
	s.notifyAgents(ctx, assignmentTopic(tenantID, execution.RuntimeEnvironmentId))
	retryCount, retryInterval := snapshotInt(execution.DefinitionSnapshot, "retryCount", 0), snapshotInt(execution.DefinitionSnapshot, "retryIntervalSeconds", 0)
	if retryable && execution.CancelRequestedAt == nil && ShouldRetry(attempt.AttemptNo, retryCount, terminalStatus) {
		retryPreferredAgentID, err := s.selectRetryPreferredAgent(ctx, tx, tenantID, execution, attempt.AgentId)
		if err != nil {
			return err
		}
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(ctx).Data(do.JobExecutionAttempt{
			Id: snowflake.GenID(), TenantId: tenantID, ExecutionId: attempt.ExecutionId, ShardId: attempt.ShardId,
			AttemptNo: attempt.AttemptNo + 1, RetryOf: attempt.Id, Status: jobmodel.ExecutionStatusQueued,
			AvailableAt: gtime.New(finishedAt.Add(time.Duration(retryInterval) * time.Second)), LeaseToken: 0,
			Retryable: true, Result: gjson.New(map[string]any{}),
		}).Insert(); err != nil {
			return err
		}
		if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Where(do.JobExecutionShard{Id: attempt.ShardId, TenantId: tenantID}).Data(do.JobExecutionShard{
			Status: jobmodel.ExecutionStatusQueued, CurrentAttempt: attempt.AttemptNo + 1, PreferredAgentId: retryPreferredAgentID,
			AssignedAgentId: 0, ErrorMessage: agentLeaseExpiredReason,
		}).Update(); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE job_execution SET status='queued',timeout_at=NULL,error_message=$3,updated_at=NOW()
			WHERE tenant_id=$1 AND id=$2`, tenantID, execution.Id, agentLeaseExpiredReason)
		return err
	}
	if _, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).Where(do.JobExecutionShard{Id: attempt.ShardId, TenantId: tenantID}).Data(do.JobExecutionShard{
		Status: terminalStatus, ErrorMessage: agentLeaseExpiredReason, FinishedAt: finished,
	}).Update(); err != nil {
		return err
	}
	_, _, err := s.finalizeTerminalExecution(ctx, tx, tenantID, execution.Id, agentLeaseExpiredReason, finishedAt)
	return err
}

func (s *Service) selectRetryPreferredAgent(ctx context.Context, tx gdb.TX, tenantID string, execution entity.JobExecution, previousAgentID int64) (int64, error) {
	strategy := snapshotString(execution.DefinitionSnapshot, "routeStrategy", "")
	if strategy != "failover" && strategy != "busyover" {
		return 0, nil
	}
	handlerType := snapshotString(execution.DefinitionSnapshot, "handlerType", "")
	var handlerParams *gjson.Json
	if execution.DefinitionSnapshot != nil {
		handlerParams = gjson.New(execution.DefinitionSnapshot.Get("handlerParams").Map())
	}
	// 重试只挑能跑这个脚本、参数对得上的节点。
	scriptCondition, scriptArgs := scriptAgentCondition("a", handlerType, handlerParams)
	agentSelector := "{}"
	if execution.DefinitionSnapshot != nil {
		agentSelector = execution.DefinitionSnapshot.Get("agentSelector", map[string]any{}).String()
	}
	var rows []struct {
		Id             int64 `json:"id"`
		AvailableSlots int   `json:"available_slots"`
		Running        int   `json:"running"`
	}
	err := tx.Model(dao.AgentNode.Table()).Ctx(ctx).As("a").Fields(`a.id,a.available_slots,
		(SELECT COUNT(*) FROM job_execution_attempt active
		 WHERE active.tenant_id=a.tenant_id AND active.agent_id=a.id
		 AND active.status IN ('dispatching','running','cancelling')) AS running`).
		Where(do.AgentNode{TenantId: tenantID, RuntimeEnvironmentId: execution.RuntimeEnvironmentId, AgentType: "task", Status: "online"}).
		Where("a.available_slots>0 AND a.deleted_at IS NULL").
		Where("a.capabilities @> jsonb_build_array(CAST(? AS text))", handlerType).
		Where(scriptCondition, scriptArgs...).
		Where("a.labels @> ?::jsonb", agentSelector).Order("a.id ASC").Scan(&rows)
	if err != nil {
		return 0, err
	}
	candidates := make([]AgentCandidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, AgentCandidate{ID: row.Id, Online: true, AvailableSlots: row.AvailableSlots, Running: row.Running})
	}
	return SelectRetryAgent(strategy, candidates, previousAgentID), nil
}

func snapshotInt(snapshot *gjson.Json, key string, fallback int) int {
	if snapshot == nil {
		return fallback
	}
	return snapshot.Get(key, fallback).Int()
}

func snapshotString(snapshot *gjson.Json, key, fallback string) string {
	if snapshot == nil {
		return fallback
	}
	return snapshot.Get(key, fallback).String()
}

func schedulerRequestID(jobID int64, scheduledAt time.Time) string {
	return fmt.Sprintf("%d:%s", jobID, scheduledAt.UTC().Format(time.RFC3339Nano))
}
