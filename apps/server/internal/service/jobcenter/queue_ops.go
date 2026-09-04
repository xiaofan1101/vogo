package jobcenter

import (
	"context"

	"vogo/internal/dao"
	jobmodel "vogo/internal/model/jobcenter"
)

func (s *Service) QueueStats(ctx context.Context, queue string) (jobmodel.QueueStats, error) {
	tenantID := tenantIdFromContext(ctx)
	var stats jobmodel.QueueStats
	var latest struct {
		Error string `json:"error"`
	}
	switch queue {
	case "job_execution":
		query := dao.JobExecution.Ctx(ctx).As("e").Where("e.tenant_id", tenantID).Where("e.deleted_at IS NULL")
		var err error
		query, err = applyExecutionSnapshotDataScope(ctx, query, "e")
		if err != nil {
			return stats, err
		}
		if err = query.Clone().Fields(`COUNT(*) AS total,
			COUNT(*) FILTER (WHERE e.status IN ('queued','dispatching')) AS pending,
			COUNT(*) FILTER (WHERE e.status IN ('running','cancelling')) AS processing,
			COUNT(*) FILTER (WHERE e.status IN ('failed','timed_out')) AS failed,
			COALESCE(EXTRACT(EPOCH FROM (NOW()-MIN(e.created_at) FILTER (WHERE e.status IN ('queued','dispatching'))))::bigint,0) AS oldest_pending_seconds`).Scan(&stats); err != nil {
			return stats, err
		}
		if err = optionalScanError(query.Clone().Fields("e.error_message AS error").WhereIn("e.status", []string{"failed", "timed_out"}).
			Order("e.created_at DESC,e.id DESC").Limit(1).Scan(&latest)); err != nil {
			return stats, err
		}
	case "job_alert_event":
		query := dao.JobAlertEvent.Ctx(ctx).As("event").
			InnerJoin("job_execution e", "e.id=event.execution_id AND e.tenant_id=event.tenant_id AND e.deleted_at IS NULL").
			Where("event.tenant_id", tenantID).Where("event.deleted_at IS NULL")
		var err error
		query, err = applyExecutionSnapshotDataScope(ctx, query, "e")
		if err != nil {
			return stats, err
		}
		if err = query.Clone().Fields(`COUNT(*) AS total,
			COUNT(*) FILTER (WHERE event.status='queued') AS pending,
			COUNT(*) FILTER (WHERE event.status='sending') AS processing,
			COUNT(*) FILTER (WHERE event.status='failed') AS failed,
			COALESCE(EXTRACT(EPOCH FROM (NOW()-MIN(event.created_at) FILTER (WHERE event.status='queued')))::bigint,0) AS oldest_pending_seconds`).Scan(&stats); err != nil {
			return stats, err
		}
		if err = optionalScanError(query.Clone().Fields("event.error_message AS error").Where("event.status", "failed").
			Order("event.created_at DESC,event.id DESC").Limit(1).Scan(&latest)); err != nil {
			return stats, err
		}
	default:
		return stats, businessError("不支持的任务队列类型")
	}
	stats.LatestError = latest.Error
	return stats, nil
}
