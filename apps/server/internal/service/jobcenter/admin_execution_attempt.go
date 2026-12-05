package jobcenter

import (
	"context"
	"fmt"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
)

const (
	// executionDetailAttemptsPerShard 是执行详情里每个分片返回的最近尝试数。一次执行最多 1000 个分片、每个分片最多 101 次尝试，
	// 返回全部尝试时一次详情可达约 10 万行，详情抽屉每秒还会刷新一次；更早的尝试按分片分页读取。
	executionDetailAttemptsPerShard = 3
	// defaultExecutionShardAttemptPageSize、maxExecutionShardAttemptPageSize 是分片尝试分页每页条数的默认值和上限，与接口校验一致。
	defaultExecutionShardAttemptPageSize = 20
	maxExecutionShardAttemptPageSize     = 200
)

// executionAttemptItemFields 是执行详情和分片尝试分页共用的尝试字段；错误文本在 SQL 里截断。
var executionAttemptItemFields = fmt.Sprintf(`a.id,a.execution_id,a.shard_id,a.agent_id,a.attempt_no,a.status,a.dispatched_at,a.started_at,a.finished_at,
		CASE WHEN a.started_at IS NULL THEN 0 ELSE (EXTRACT(EPOCH FROM (COALESCE(a.finished_at,NOW())-a.started_at))*1000)::bigint END AS duration_ms,LEFT(a.error_message,%d) AS error`, maxListedErrorRunes)

// recentExecutionAttempts 返回执行每个分片最近 executionDetailAttemptsPerShard 次尝试，按分片、尝试序号升序。
func recentExecutionAttempts(ctx context.Context, tenantId string, executionId int64) ([]jobmodel.ExecutionAttemptItem, error) {
	items := make([]jobmodel.ExecutionAttemptItem, 0)
	ids, err := recentShardAttemptIds(ctx, tenantId, executionId, executionDetailAttemptsPerShard)
	if err != nil || len(ids) == 0 {
		return items, err
	}
	err = dao.JobExecutionAttempt.Ctx(ctx).As("a").Fields(executionAttemptItemFields).
		Where("a.tenant_id", tenantId).Where("a.execution_id", executionId).WhereIn("a.id", ids).Where("a.deleted_at IS NULL").
		Order("a.shard_id ASC,a.attempt_no ASC").Scan(&items)
	return renderAttemptErrors(ctx, items), err
}

// renderAttemptErrors 按查看人的语言显示尝试的 error_message（见 executionErrorText）。
func renderAttemptErrors(ctx context.Context, items []jobmodel.ExecutionAttemptItem) []jobmodel.ExecutionAttemptItem {
	for index := range items {
		items[index].Error = executionErrorText(ctx, items[index].Error)
	}
	return items
}

// recentShardAttemptIds 返回执行每个分片最近 perShard 次未删除尝试的 ID。LATERAL 子查询沿 (tenant_id, shard_id, attempt_no)
// 唯一索引倒序为每个分片只读 perShard 行，不扫描更早的尝试。
func recentShardAttemptIds(ctx context.Context, tenantId string, executionId int64, perShard int) ([]int64, error) {
	var rows []struct {
		Id int64 `json:"id"`
	}
	if err := dao.JobExecutionAttempt.DB().Ctx(ctx).Raw(`SELECT recent.id FROM job_execution_shard s
		CROSS JOIN LATERAL (SELECT a.id FROM job_execution_attempt a
			WHERE a.tenant_id=s.tenant_id AND a.shard_id=s.id AND a.deleted_at IS NULL
			ORDER BY a.attempt_no DESC LIMIT ?) recent
		WHERE s.tenant_id=? AND s.execution_id=? AND s.deleted_at IS NULL`, perShard, tenantId, executionId).Scan(&rows); err != nil {
		return nil, optionalScanError(err)
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.Id)
	}
	return ids, nil
}

// ExecutionShardAttempts 按分片分页返回尝试，按尝试序号升序。执行详情每个分片只带最近几次尝试，完整记录在这里读取。
func (s *Service) ExecutionShardAttempts(ctx context.Context, input jobmodel.ExecutionShardAttemptsInput) (*jobmodel.ExecutionShardAttemptsOutput, error) {
	if _, err := s.executionWithAccess(ctx, input.ExecutionId); err != nil {
		return nil, err
	}
	tenantId := tenantIdFromContext(ctx)
	shards, err := dao.JobExecutionShard.Ctx(ctx).Where(do.JobExecutionShard{Id: input.ShardId, TenantId: tenantId, ExecutionId: input.ExecutionId}).
		Where("deleted_at IS NULL").Count()
	if err != nil {
		return nil, err
	}
	if shards == 0 {
		return nil, permissionError("job.shard_not_found_or_forbidden")
	}
	page, pageSize := executionShardAttemptPage(input.PageInput)
	model := dao.JobExecutionAttempt.Ctx(ctx).As("a").Where("a.tenant_id", tenantId).Where("a.execution_id", input.ExecutionId).
		Where("a.shard_id", input.ShardId).Where("a.deleted_at IS NULL")
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.ExecutionAttemptItem, 0)
	err = model.Fields(executionAttemptItemFields).Order("a.attempt_no ASC").Limit((page-1)*pageSize, pageSize).Scan(&items)
	return &jobmodel.ExecutionShardAttemptsOutput{Items: renderAttemptErrors(ctx, items), Total: total}, err
}

// executionShardAttemptPage 把页码和每页条数收进接口允许的范围。
func executionShardAttemptPage(input jobmodel.PageInput) (int, int) {
	pageSize := input.PageSize
	if pageSize < 1 {
		pageSize = defaultExecutionShardAttemptPageSize
	}
	return max(input.Page, 1), min(pageSize, maxExecutionShardAttemptPageSize)
}
