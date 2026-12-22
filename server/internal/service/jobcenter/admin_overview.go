package jobcenter

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
)

func (s *Service) Overview(ctx context.Context) (*jobmodel.OverviewOutput, error) {
	tenantID := tenantIdFromContext(ctx)
	var output jobmodel.OverviewOutput
	jobQuery := dao.JobDefinition.Ctx(ctx).As("j").Where("j.tenant_id", tenantID).Where("j.deleted_at IS NULL")
	var err error
	jobQuery, err = applyJobDataScope(ctx, jobQuery, "j")
	if err != nil {
		return nil, err
	}
	if output.JobCount, err = jobQuery.Clone().Count(); err != nil {
		return nil, err
	}
	if output.EnabledJobCount, err = jobQuery.Clone().Where("j.status", jobmodel.StatusEnabled).Count(); err != nil {
		return nil, err
	}
	// 在库内按可见任务的环境去重，避免把单列结果扫描为零值 ID。
	environments := jobQuery.Clone().Fields("j.runtime_environment_id")
	now := time.Now()
	nodes := dao.AgentNode.Ctx(ctx).Where("tenant_id", tenantID).Where("agent_type", "task").WhereIn("runtime_environment_id", environments)
	if output.AgentCount, err = nodes.Clone().Count(); err != nil {
		return nil, err
	}
	if output.OnlineAgentCount, err = nodes.Clone().Where("status", "online").WhereGTE("last_seen_at", s.agentOnlineSince(now)).Count(); err != nil {
		return nil, err
	}
	executions := dao.JobExecution.Ctx(ctx).As("e").Where("e.tenant_id", tenantID)
	executions, err = applyExecutionSnapshotDataScope(ctx, executions, "e")
	if err != nil {
		return nil, err
	}
	if output.RunningExecutionCount, err = filterExecutionStatus(executions.Clone(), "active").Count(); err != nil {
		return nil, err
	}
	if output.QueuedExecutionCount, err = filterExecutionStatus(executions.Clone(), "queued").Count(); err != nil {
		return nil, err
	}
	location, err := scheduleLocation(defaultJobTimezone(ctx))
	if err != nil {
		return nil, err
	}
	year, month, day := now.In(location).Date()
	from := time.Date(year, month, day, 0, 0, 0, 0, location)
	to := from.AddDate(0, 0, 1)
	output.TodayFrom = from.Format(time.RFC3339)
	output.TodayTo = to.Format(time.RFC3339)
	today := executions.WhereGTE("e.created_at", from).WhereLT("e.created_at", to)
	if err = fillExecutionTrend(today.Clone(), from, to, &output); err != nil {
		return nil, err
	}
	if output.TodayFailedCount+output.TodayTimedOutCount > 0 {
		allowed, err := canListExecutions(ctx)
		if err != nil {
			return nil, err
		}
		if allowed {
			// 任务更名后仍按 ID 合并，展示最近一次异常时的快照名称。
			err = filterExecutionStatus(today, "abnormal").
				Fields(`e.job_id,(array_agg(e.job_name ORDER BY e.created_at DESC,e.id DESC))[1] AS job_name,COUNT(*) AS failures`).
				Group("e.job_id").Order("failures DESC,e.job_id ASC").Limit(5).Scan(&output.FailureRanking)
			if err != nil {
				return nil, err
			}
		}
	}
	return &output, nil
}

func canListExecutions(ctx context.Context) (bool, error) {
	return systemaccess.HasAnyAccessCode(ctx, userIdFromContext(ctx), []string{"job-center:execution:list"})
}

// 以当天零点的绝对时间分桶，夏令时切换的日期不会被固定成 24 小时。
// 总数和各状态数来自同一份结果，避免执行状态变化导致分母和分子不一致。
func fillExecutionTrend(today *gdb.Model, from, to time.Time, output *jobmodel.OverviewOutput) error {
	for start := from; start.Before(to); start = start.Add(time.Hour) {
		end := start.Add(time.Hour)
		if end.After(to) {
			end = to
		}
		output.Trend = append(output.Trend, jobmodel.ExecutionBucket{From: start.Format(time.RFC3339), To: end.Format(time.RFC3339)})
	}
	var counts []struct {
		Bucket int
		Status string
		Total  int
	}
	fields := fmt.Sprintf("FLOOR((EXTRACT(EPOCH FROM e.created_at)-%d)/3600) AS bucket,e.status,COUNT(*) AS total", from.Unix())
	if err := today.Fields(fields).Group("bucket,e.status").Scan(&counts); err != nil {
		return err
	}
	for _, row := range counts {
		if row.Bucket < 0 || row.Bucket >= len(output.Trend) {
			continue
		}
		point := &output.Trend[row.Bucket]
		point.Total += row.Total
		output.TodayExecutionCount += row.Total
		switch row.Status {
		case jobmodel.ExecutionStatusSucceeded:
			output.TodaySuccessCount += row.Total
		case jobmodel.ExecutionStatusFailed:
			output.TodayFailedCount += row.Total
			point.Abnormal += row.Total
		case jobmodel.ExecutionStatusTimedOut:
			output.TodayTimedOutCount += row.Total
			point.Abnormal += row.Total
		}
	}
	return nil
}
