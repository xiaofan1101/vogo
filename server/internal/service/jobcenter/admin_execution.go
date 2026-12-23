package jobcenter

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/viewtime"
)

const (
	// maxListedErrorRunes 是执行列表和详情返回的错误文本字符上限，在 SQL 里截断。Agent 上报的错误最长 64 KiB，
	// 取消原因会写进执行的全部分片和尝试；整页或整个执行返回原文会被放大上千倍。分片的完整结果走分片结果接口。
	maxListedErrorRunes = 512
	// defaultExecutionLogPageItems、maxExecutionLogPageItems 是日志接口每页条数的默认值和上限。
	defaultExecutionLogPageItems = 200
	maxExecutionLogPageItems     = 1000
	// maxExecutionLogPageBytes 是一页日志内容的字节上限。日志块最长 64 KiB，只按条数分页时一页可达 64 MiB；
	// 累计超过上限时提前结束本页并返回 hasMore，前端按游标继续读取。JSON 转义最多把内容放大约 6 倍，单个响应仍有界。
	maxExecutionLogPageBytes = 1 << 20
)

// executionItemFields 是执行列表和详情共用的字段；错误文本在 SQL 里截断，避免读出整段长文本。
var executionItemFields = fmt.Sprintf(`e.id,e.job_id,e.parent_execution_id,e.created_at,
        GREATEST(0,(EXTRACT(EPOCH FROM (COALESCE(e.started_at,e.finished_at,NOW())-e.created_at))*1000)::bigint) AS queued_ms,
        e.job_code,e.job_name,e.definition_snapshot->>'handlerType' AS handler_type,e.trigger_type,e.status,e.progress,e.total_shards,e.success_shards,e.failed_shards,
		e.scheduled_at,e.started_at,e.finished_at,CASE WHEN e.started_at IS NULL THEN 0 ELSE (EXTRACT(EPOCH FROM (COALESCE(e.finished_at,NOW())-e.started_at))*1000)::bigint END AS duration_ms,LEFT(e.error_message,%d) AS error`, maxListedErrorRunes)

func filterExecutionStatus(model *gdb.Model, status string) *gdb.Model {
	switch status {
	case "":
		return model
	case "active":
		return model.WhereIn("e.status", []string{"dispatching", "running", "cancelling"})
	case "abnormal":
		return model.WhereIn("e.status", []string{jobmodel.ExecutionStatusFailed, jobmodel.ExecutionStatusTimedOut})
	default:
		return model.Where("e.status", status)
	}
}

func (s *Service) ExecutionList(ctx context.Context, input jobmodel.ExecutionListInput) (*jobmodel.ExecutionListOutput, error) {
	// 页面列表：总数先数到上限，真实总数由页面再请求一次。
	ctx = pgmodel.WithCappedListTotal(ctx)
	createdAt, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	startedAt, err := listfilter.ParseInclusiveTimeRange(input.StartedFrom, input.StartedTo)
	if err != nil {
		return nil, err
	}
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobExecution.Ctx(ctx).As("e").Where("e.tenant_id", tenantId)
	model, err = applyExecutionSnapshotDataScope(ctx, model, "e")
	if err != nil {
		return nil, err
	}
	if input.ExecutionId > 0 {
		model = model.Where("e.id", input.ExecutionId)
	}
	if input.JobId > 0 {
		model = model.Where("e.job_id", input.JobId)
	}
	model = filterExecutionStatus(model, input.Status)
	model = startedAt.Apply(model, "e.started_at")
	if input.TriggerType != "" {
		model = model.Where("e.trigger_type", input.TriggerType)
	}
	model = createdAt.Apply(model, "e.created_at")
	total, totalCapped, err := pgmodel.ListTotal(ctx, model)
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.ExecutionItem, 0)
	// 概览首条、排队列表和导出共用同一排序；创建时间相同以 ID 区分。
	order := "e.created_at DESC, e.id DESC"
	if input.Status == jobmodel.ExecutionStatusQueued {
		order = "e.created_at ASC, e.id ASC"
	}
	page, err := pgmodel.LargePage(model, "e.id", order, pgmodel.ListPage{Page: input.Page, Size: input.PageSize, Total: total, TotalCapped: totalCapped})
	if err != nil {
		return nil, err
	}
	err = page.Fields(executionItemFields).Scan(&items)
	if err == nil {
		err = fillRetryAccess(ctx, items)
	}
	for index := range items {
		items[index].Error = executionErrorText(ctx, items[index].Error)
	}
	return &jobmodel.ExecutionListOutput{Items: items, Total: total, TotalCapped: totalCapped}, err
}

func retryableStatus(status string) bool {
	return status == jobmodel.ExecutionStatusFailed || status == jobmodel.ExecutionStatusTimedOut || status == jobmodel.ExecutionStatusCancelled
}

// 重试看当前任务的权限和处理器类型。按页批量查，已删除和无权访问的任务不可重试。
// 按钮仅作提示，执行重试时仍由 ExecutionRetry 在事务中重新鉴权。
func fillRetryAccess(ctx context.Context, items []jobmodel.ExecutionItem) error {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		if retryableStatus(item.Status) {
			ids = append(ids, item.JobId)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	uid := userIdFromContext(ctx)
	allowed, err := systemaccess.HasAnyAccessCode(ctx, uid, []string{"job-center:execution:retry"})
	if err != nil || !allowed {
		return err
	}
	scripts, err := systemaccess.HasAnyAccessCode(ctx, uid, []string{"job-center:job:script"})
	if err != nil {
		return err
	}
	query, err := applyJobDataScope(ctx, dao.JobDefinition.Ctx(ctx).As("j").Where("j.tenant_id", tenantIdFromContext(ctx)).WhereIn("j.id", ids), "j")
	if err != nil {
		return err
	}
	if !scripts {
		query = query.Where("j.handler_type", "http")
	}
	values, err := query.Fields("j.id").Array()
	if err != nil {
		return err
	}
	permitted := make(map[int64]bool, len(values))
	for _, id := range values {
		permitted[id.Int64()] = true
	}
	for i, item := range items {
		items[i].CanRetry = retryableStatus(item.Status) && permitted[item.JobId]
	}
	return nil
}

// executionErrorText 按查看人的语言显示执行、分片和尝试的 error_message：系统写的原因存编码（见 scheduler.go），
// 按语言渲染；Agent 上报的错误和管理员填写的取消原因没有登记，原样返回。
func executionErrorText(ctx context.Context, stored string) string {
	return i18n.T(ctx, stored, nil)
}

func (s *Service) executionWithAccess(ctx context.Context, id int64) (*jobmodel.ExecutionItem, error) {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobExecution.Ctx(ctx).As("e").Where("e.tenant_id", tenantId).Where("e.id", id)
	var err error
	model, err = applyExecutionSnapshotDataScope(ctx, model, "e")
	if err != nil {
		return nil, err
	}
	var item jobmodel.ExecutionItem
	err = optionalScanError(model.Fields(executionItemFields).Scan(&item))
	if err != nil {
		return nil, err
	}
	if item.Id == 0 {
		return nil, permissionError("job.execution_not_found_or_forbidden")
	}
	return &item, nil
}

func (s *Service) ExecutionDetail(ctx context.Context, id int64) (*jobmodel.ExecutionDetailOutput, error) {
	item, err := s.executionWithAccess(ctx, id)
	if err != nil {
		return nil, err
	}
	items := []jobmodel.ExecutionItem{*item}
	if err = fillRetryAccess(ctx, items); err != nil {
		return nil, err
	}
	item = &items[0]
	item.Error = executionErrorText(ctx, item.Error)
	output := &jobmodel.ExecutionDetailOutput{ExecutionItem: *item, Result: json.RawMessage(`{}`), Shards: []jobmodel.ExecutionShardItem{}, Attempts: []jobmodel.ExecutionAttemptItem{}}
	var payload struct {
		Result *gjson.Json `json:"result"`
	}
	if err = optionalScanError(dao.JobExecution.Ctx(ctx).Fields("result").Where(do.JobExecution{Id: id, TenantId: tenantIdFromContext(ctx)}).Scan(&payload)); err != nil {
		return nil, err
	}
	if payload.Result != nil {
		output.Result = json.RawMessage(payload.Result.MustToJson())
	}
	// Unscoped：节点只为显示名字（左连接），跑过分片的节点删了，分片和节点原来的名字照样显示；分片表没有软删除。
	if err = dao.JobExecutionShard.Ctx(ctx).As("s").Unscoped().LeftJoin("agent_node a", "a.id=s.assigned_agent_id AND a.tenant_id=s.tenant_id").
		Fields(fmt.Sprintf(`s.id,s.execution_id,s.shard_index,s.shard_total,s.status,s.current_attempt,s.assigned_agent_id AS agent_id,COALESCE(a.name,a.agent_id,'') AS agent_name,s.started_at,s.finished_at,LEFT(s.error_message,%d) AS error,
			(SELECT COUNT(*) FROM job_execution_attempt c WHERE c.tenant_id=s.tenant_id AND c.shard_id=s.id) AS attempt_count`, maxListedErrorRunes)).
		Where("s.tenant_id", tenantIdFromContext(ctx)).Where("s.execution_id", id).Order("s.shard_index ASC").Scan(&output.Shards); err != nil {
		return nil, err
	}
	for index := range output.Shards {
		output.Shards[index].Error = executionErrorText(ctx, output.Shards[index].Error)
	}
	output.Attempts, err = recentExecutionAttempts(ctx, tenantIdFromContext(ctx), id)
	return output, err
}

// ExecutionShardResult 返回单个分片的完整结果。执行汇总只保存各分片的截断摘要，完整输出按分片读取。
func (s *Service) ExecutionShardResult(ctx context.Context, executionId, shardId int64) (*jobmodel.ExecutionShardResultOutput, error) {
	if _, err := s.executionWithAccess(ctx, executionId); err != nil {
		return nil, err
	}
	var row struct {
		Id         int64       `json:"id"`
		ShardIndex int         `json:"shard_index"`
		Status     string      `json:"status"`
		Result     *gjson.Json `json:"result"`
	}
	if err := optionalScanError(dao.JobExecutionShard.Ctx(ctx).Fields("id,shard_index,status,result").
		Where(do.JobExecutionShard{Id: shardId, TenantId: tenantIdFromContext(ctx), ExecutionId: executionId}).Scan(&row)); err != nil {
		return nil, err
	}
	if row.Id == 0 {
		return nil, permissionError("job.shard_not_found_or_forbidden")
	}
	output := &jobmodel.ExecutionShardResultOutput{ShardId: row.Id, ShardIndex: row.ShardIndex, Status: row.Status, Result: json.RawMessage(`{}`)}
	if row.Result != nil {
		output.Result = json.RawMessage(row.Result.MustToJson())
	}
	return output, nil
}

func (s *Service) ExecutionCancel(ctx context.Context, input jobmodel.ExecutionActionInput) error {
	if err := validateExecutionActionReason(input.Reason); err != nil {
		return err
	}
	item, err := s.executionWithAccess(ctx, input.Id)
	if err != nil {
		return err
	}
	if item.Status == jobmodel.ExecutionStatusSucceeded || item.Status == jobmodel.ExecutionStatusFailed || item.Status == jobmodel.ExecutionStatusTimedOut || item.Status == jobmodel.ExecutionStatusCancelled || item.Status == jobmodel.ExecutionStatusSkipped {
		return businessError("job.execution_finished_cannot_cancel")
	}
	tenantId := tenantIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		s.notifyAgents(txCtx, commandTopic(tenantId))
		// 与 Agent 完成、租约回收相同的加锁顺序：先按 ID 锁未结束的尝试，再锁执行行并记下取消请求。之后生成重试的路径都在
		// 执行行锁下检查这个标记；并发提交的重试尝试在本事务后面的语句里可见，同样被取消。
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).Fields("id").
			Where(do.JobExecutionAttempt{TenantId: tenantId, ExecutionId: input.Id}).
			WhereIn("status", []string{"queued", "dispatching", "running", "cancelling"}).Order("id ASC").LockUpdate().Array(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, `UPDATE job_execution SET cancel_requested_at=COALESCE(cancel_requested_at,NOW()),updated_at=NOW()
			WHERE tenant_id=$1 AND id=$2`, tenantId, input.Id); err != nil {
			return err
		}
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).Where(do.JobExecutionAttempt{TenantId: tenantId, ExecutionId: input.Id}).WhereIn("status", []string{"queued", "dispatching"}).Data(do.JobExecutionAttempt{Status: jobmodel.ExecutionStatusCancelled, FinishedAt: gtime.Now(), ErrorMessage: input.Reason}).Update(); err != nil {
			return err
		}
		// 已因超时转为 cancelling 的尝试同样改写原因：节点回报“已取消”时按人工取消结算，不再当成超时。
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).Where(do.JobExecutionAttempt{TenantId: tenantId, ExecutionId: input.Id}).WhereIn("status", []string{jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}).Data(do.JobExecutionAttempt{Status: jobmodel.ExecutionStatusCancelling, ErrorMessage: input.Reason}).Update(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, `UPDATE job_execution_shard s
			SET status='cancelled',finished_at=NOW(),error_message=$3,updated_at=NOW()
			WHERE s.tenant_id=$1 AND s.execution_id=$2 AND s.status NOT IN ('succeeded','failed','timed_out','cancelled','skipped')
			AND NOT EXISTS (SELECT 1 FROM job_execution_attempt a WHERE a.tenant_id=s.tenant_id AND a.shard_id=s.id
				AND a.status IN ('running','cancelling'))`, tenantId, input.Id, input.Reason); err != nil {
			return err
		}
		active, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).Where(do.JobExecutionAttempt{TenantId: tenantId, ExecutionId: input.Id}).WhereIn("status", []string{jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}).Count()
		if err != nil {
			return err
		}
		if active > 0 {
			if _, err = tx.Model(dao.JobExecution.Table()).Ctx(txCtx).Where(do.JobExecution{Id: input.Id, TenantId: tenantId}).Data(do.JobExecution{
				Status: jobmodel.ExecutionStatusCancelling, ErrorMessage: input.Reason,
			}).Update(); err != nil {
				return err
			}
		}
		if active == 0 {
			finishedAt := time.Now().UTC()
			_, _, finalizeErr := s.finalizeTerminalExecution(txCtx, tx, tenantId, input.Id, input.Reason, finishedAt)
			return finalizeErr
		}
		return nil
	})
}

func (s *Service) ExecutionRetry(ctx context.Context, input jobmodel.ExecutionActionInput) (*jobmodel.JobTriggerOutput, error) {
	if err := validateExecutionActionReason(input.Reason); err != nil {
		return nil, err
	}
	item, err := s.executionWithAccess(ctx, input.Id)
	if err != nil {
		return nil, err
	}
	if !retryableStatus(item.Status) {
		return nil, businessError("job.execution_retry_not_allowed")
	}
	tenantId := tenantIdFromContext(ctx)
	if _, err = authorizeJobTrigger(ctx, tenantId, item.JobId); err != nil {
		return nil, err
	}
	// A manual retry may intentionally rerun a disabled job, but it must use the
	// current job definition and pass its current department data scope.
	return s.triggerJob(ctx, tenantId, item.JobId, "retry", fmt.Sprintf("manual:%d:%d", input.Id, input.OperatorId), map[string]any{"retryOfExecutionId": input.Id, "reason": input.Reason}, input.Id, input.OperatorId, nil, false, true)
}

func encodeLogCursor(id int64) string {
	if id <= 0 {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(id, 10)))
}

func decodeLogCursor(cursor string) (int64, error) {
	if strings.TrimSpace(cursor) == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, inputError("job.log_cursor_invalid")
	}
	id, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || id < 0 {
		return 0, inputError("job.log_cursor_invalid")
	}
	return id, nil
}

func (s *Service) ExecutionLogs(ctx context.Context, input jobmodel.ExecutionLogsInput) (*jobmodel.ExecutionLogsOutput, error) {
	item, err := s.executionWithAccess(ctx, input.ExecutionId)
	if err != nil {
		return nil, err
	}
	cursor, err := decodeLogCursor(input.Cursor)
	if err != nil {
		return nil, err
	}
	if input.Limit < 1 {
		input.Limit = defaultExecutionLogPageItems
	}
	input.Limit = min(input.Limit, maxExecutionLogPageItems)
	ids, hasMore, err := executionLogPageIds(ctx, tenantIdFromContext(ctx), input.ExecutionId, cursor, input.Limit)
	if err != nil {
		return nil, err
	}
	output := &jobmodel.ExecutionLogsOutput{Items: []jobmodel.ExecutionLogItem{}, NextCursor: input.Cursor, HasMore: hasMore, Terminal: executionTerminal(item.Status)}
	if len(ids) == 0 {
		return output, nil
	}
	var rows []struct {
		Seq        int64       `json:"seq"`
		ShardIndex int         `json:"shard_index"`
		AttemptNo  int         `json:"attempt_no"`
		Stream     string      `json:"stream"`
		Level      string      `json:"level"`
		Content    string      `json:"content"`
		LoggedAt   *gtime.Time `json:"logged_at"`
	}
	err = dao.JobLogChunk.Ctx(ctx).As("l").InnerJoin("job_execution_shard s", "s.id=l.shard_id AND s.tenant_id=l.tenant_id").InnerJoin("job_execution_attempt a", "a.id=l.attempt_id AND a.tenant_id=l.tenant_id").
		Fields("l.seq,s.shard_index,a.attempt_no,l.stream,l.level,l.content,l.logged_at").Where("l.tenant_id", tenantIdFromContext(ctx)).Where("l.execution_id", input.ExecutionId).
		WhereIn("l.id", ids).Order("l.id ASC").Scan(&rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		content := executionLogContent(ctx, row.Stream, row.Seq, row.Content)
		output.Items = append(output.Items, jobmodel.ExecutionLogItem{Seq: row.Seq, ShardIndex: row.ShardIndex, AttemptNo: row.AttemptNo, Stream: row.Stream, Level: row.Level, Content: content, LoggedAt: viewtime.Format(row.LoggedAt)})
	}
	// 游标按选中的最后一块推进：即使该块随后被清理、没有出现在结果里，下一页也不会重复读取。
	output.NextCursor = encodeLogCursor(ids[len(ids)-1])
	return output, nil
}

// executionLogPageIds 先只读取游标之后日志块的 ID 和内容字节数，按条数和字节双重上限选出本页，再按 ID 读取内容，
// 读取的内容量不超过 maxExecutionLogPageBytes 加一块。
func executionLogPageIds(ctx context.Context, tenantId string, executionId, cursor int64, limit int) ([]int64, bool, error) {
	var candidates []struct {
		Id    int64 `json:"id"`
		Bytes int   `json:"bytes"`
	}
	if err := dao.JobLogChunk.Ctx(ctx).Fields("id,octet_length(content) AS bytes").
		Where("tenant_id", tenantId).Where("execution_id", executionId).Where("id > ?", cursor).
		Order("id ASC").Limit(limit + 1).Scan(&candidates); err != nil {
		return nil, false, err
	}
	sizes := make([]int, 0, len(candidates))
	for _, candidate := range candidates {
		sizes = append(sizes, candidate.Bytes)
	}
	count, hasMore := fitExecutionLogPage(sizes, limit, maxExecutionLogPageBytes)
	ids := make([]int64, 0, count)
	for _, candidate := range candidates[:count] {
		ids = append(ids, candidate.Id)
	}
	return ids, hasMore, nil
}

// fitExecutionLogPage 返回本页能放下的前导日志块数，以及之后是否还有日志。首块总会放入，单块超过上限时分页仍能前进。
func fitExecutionLogPage(sizes []int, limit, maxBytes int) (int, bool) {
	total := 0
	for index, size := range sizes {
		if index == limit || (index > 0 && total+size > maxBytes) {
			return index, true
		}
		total += size
	}
	return len(sizes), false
}

func executionTerminal(status string) bool {
	switch status {
	case jobmodel.ExecutionStatusSucceeded, jobmodel.ExecutionStatusFailed, jobmodel.ExecutionStatusTimedOut, jobmodel.ExecutionStatusCancelled, jobmodel.ExecutionStatusSkipped:
		return true
	default:
		return false
	}
}
