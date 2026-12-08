package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	jobmodel "vogo/internal/model/jobcenter"
)

const (
	// maxJobShardCount 是单次执行的分片上限（含分片广播展开后的 Agent 数）。分片与尝试按批写入，
	// 1000 片约 2000 行，能在一个短事务内完成；需要更大并行度时应拆成多个任务。
	maxJobShardCount = 1000
	// minScheduleIntervalSeconds 是自动调度（Cron、固定间隔、固定延时）两次触发的最小间隔。
	// 调度扫描默认每秒一次，秒级调度会让单个任务每天产生 8.6 万次执行；10 秒仍满足近实时轮询，
	// 同时把单个任务的自动执行速率限制在每天 8640 次以内。
	minScheduleIntervalSeconds = 10
	// maxTenantActiveExecutions 是单个租户未结束（queued/dispatching/running/cancelling）执行数上限。
	// Agent 认领和调度都按租户统计活动执行，上限让这些查询在任何租户下都有界。
	maxTenantActiveExecutions = 1000
	// maxTenantActiveShards 是单个租户未结束分片总数上限，相当于 10 个满分片执行同时在途。
	// 认领查询按环境和任务统计活动尝试，活动分片有界才能让单次认领的代价有界。
	maxTenantActiveShards = 10 * maxJobShardCount
	// queuedAttemptExpiry 是尝试可被领取后无人认领的最长等待时间。超时且所在环境没有在线 Agent 能认领的尝试按失败结束，
	// 执行进入终态后才会被保留期清理回收，也不再占用租户配额。
	queuedAttemptExpiry = 24 * time.Hour
	// schedulerTenantTimeBudget 和 schedulerTenantExecutionBudget 是单个租户在一轮调度扫描中
	// 可用的时间和新建执行数。用尽后剩余的到期任务留到下一轮，一个租户不能占住整轮调度。
	schedulerTenantTimeBudget      = 2 * time.Second
	schedulerTenantExecutionBudget = 200
	// executionInsertBatchSize 是分片和尝试批量写入的每批行数，单批参数个数远低于 PostgreSQL 65535 的上限。
	executionInsertBatchSize = 500
	// tenantExecutionRateWindow、maxTenantExecutionsPerWindow、maxTenantShardsPerWindow 是租户新建执行的速率配额，
	// 统计窗口内新建的全部执行（含 discard_later 跳过、cover_early 覆盖和随后立即结束的执行）。
	// 未结束配额只约束同时在途的数量，执行一结束就释放；速率配额约束写入量，使保留期清理能跟上（推算见 maintenance.go）。
	// 600 次/分钟：100 个按最小间隔 10 秒调度的任务可全部按时触发，手动和开放 API 仍可每秒突发 10 次。
	// 10000 片/分钟：与未结束分片上限相同，相当于每分钟 10 个满分片执行。
	tenantExecutionRateWindow    = time.Minute
	maxTenantExecutionsPerWindow = 600
	maxTenantShardsPerWindow     = maxTenantActiveShards
)

var (
	activeExecutionStatuses = []string{
		jobmodel.ExecutionStatusQueued, jobmodel.ExecutionStatusDispatching,
		jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling,
	}
	// errJobQuotaExceeded 标记触发因分片上限或租户配额被拒绝。手动和开放 API 触发直接返回给调用方，
	// 调度触发会跳过本次并记录日志，不会隔离任务；依赖触发跳过该子任务并记录日志，父执行照常结算。
	errJobQuotaExceeded = errors.New("job quota exceeded")
)

// lockTenantJobQuotaTx 串行化同一租户的触发入口（手动触发、重试、开放 API 触发、调度扫描），
// 使配额的“统计后写入”不会被并发触发突破。它必须是事务中第一把锁：持有它的事务之后才会锁任务行，
// 而只锁任务行的事务（Agent 完成、父任务依赖触发）不会再等待它，因此不会形成锁环。
func lockTenantJobQuotaTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantID+":job-active-quota")
	return err
}

// ensureTenantJobQuotaTx 在新建可执行的执行前检查分片上限和租户的未结束执行、分片配额。
// 父任务依赖触发发生在 Agent 完成事务内，不持有配额锁，此时检查是尽力而为的软上限。
func ensureTenantJobQuotaTx(ctx context.Context, tx gdb.TX, tenantID string, newShards int) error {
	if newShards > maxJobShardCount {
		return businessErrorWrap(errJobQuotaExceeded, "job.execution_shard_limit", i18n.Params{"max": maxJobShardCount})
	}
	activeExecutions, err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).
		Where("tenant_id", tenantID).WhereIn("status", activeExecutionStatuses).Count()
	if err != nil {
		return err
	}
	if activeExecutions+1 > maxTenantActiveExecutions {
		return businessErrorWrap(errJobQuotaExceeded, "job.tenant_active_execution_limit", i18n.Params{"max": maxTenantActiveExecutions})
	}
	activeShards, err := tx.Model(dao.JobExecutionShard.Table()).Ctx(ctx).
		Where("tenant_id", tenantID).WhereIn("status", activeExecutionStatuses).Count()
	if err != nil {
		return err
	}
	if activeShards+newShards > maxTenantActiveShards {
		return businessErrorWrap(errJobQuotaExceeded, "job.tenant_active_shard_limit", i18n.Params{"max": maxTenantActiveShards})
	}
	return nil
}

// ensureTenantExecutionRateTx 检查租户在 tenantExecutionRateWindow 内新建的执行数和分片数。
// 统计不区分状态，也不排除软删除：跳过、覆盖和立即结束的执行同样写入了快照和触发参数。
// 与 ensureTenantJobQuotaTx 一样依赖 lockTenantJobQuotaTx 串行化；父任务依赖触发不持锁，是软上限。
func ensureTenantExecutionRateTx(ctx context.Context, tx gdb.TX, tenantID string, newShards int) error {
	var created struct {
		Executions int `json:"executions"`
		Shards     int `json:"shards"`
	}
	if err := tx.Model(dao.JobExecution.Table()).Ctx(ctx).Unscoped().
		Fields("COUNT(*) AS executions,COALESCE(SUM(total_shards),0) AS shards").
		Where("tenant_id", tenantID).
		Where("created_at >= NOW() - ?::interval", fmt.Sprintf("%d seconds", int(tenantExecutionRateWindow/time.Second))).
		Scan(&created); err != nil {
		return err
	}
	if created.Executions+1 > maxTenantExecutionsPerWindow {
		return businessErrorWrap(errJobQuotaExceeded, "job.tenant_execution_rate_limit", i18n.Params{"max": maxTenantExecutionsPerWindow})
	}
	if created.Shards+newShards > maxTenantShardsPerWindow {
		return businessErrorWrap(errJobQuotaExceeded, "job.tenant_shard_rate_limit", i18n.Params{"max": maxTenantShardsPerWindow})
	}
	return nil
}

func isJobQuotaExceeded(err error) bool {
	return errors.Is(err, errJobQuotaExceeded)
}
