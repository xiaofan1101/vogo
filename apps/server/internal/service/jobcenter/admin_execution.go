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
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
)

func (s *Service) ExecutionList(ctx context.Context, input jobmodel.ExecutionListInput) (*jobmodel.ExecutionListOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobExecution.Ctx(ctx).As("e").Where("e.tenant_id", tenantId).Where("e.deleted_at IS NULL")
	var err error
	model, err = applyExecutionSnapshotDataScope(ctx, model, "e")
	if err != nil {
		return nil, err
	}
	if input.JobId > 0 {
		model = model.Where("e.job_id", input.JobId)
	}
	if input.Status != "" {
		model = model.Where("e.status", input.Status)
	}
	if input.TriggerType != "" {
		model = model.Where("e.trigger_type", input.TriggerType)
	}
	if input.StartedFrom != "" {
		model = model.Where("e.created_at >= ?", input.StartedFrom)
	}
	if input.StartedTo != "" {
		model = model.Where("e.created_at <= ?", input.StartedTo)
	}
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.ExecutionItem, 0)
	err = model.Fields(`e.id,e.job_id,e.job_code,e.job_name,e.definition_snapshot->>'handlerType' AS handler_type,e.trigger_type,e.status,e.progress,e.total_shards,e.success_shards,e.failed_shards,
		e.scheduled_at,e.started_at,e.finished_at,CASE WHEN e.started_at IS NULL THEN 0 ELSE (EXTRACT(EPOCH FROM (COALESCE(e.finished_at,NOW())-e.started_at))*1000)::bigint END AS duration_ms,e.error_message AS error`).
		Order("e.created_at DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&items)
	return &jobmodel.ExecutionListOutput{Items: items, Total: total}, err
}

func (s *Service) executionWithAccess(ctx context.Context, id int64) (*jobmodel.ExecutionItem, error) {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobExecution.Ctx(ctx).As("e").Where("e.tenant_id", tenantId).Where("e.id", id).Where("e.deleted_at IS NULL")
	var err error
	model, err = applyExecutionSnapshotDataScope(ctx, model, "e")
	if err != nil {
		return nil, err
	}
	var item jobmodel.ExecutionItem
	err = optionalScanError(model.Fields(`e.id,e.job_id,e.job_code,e.job_name,e.definition_snapshot->>'handlerType' AS handler_type,e.trigger_type,e.status,e.progress,e.total_shards,e.success_shards,e.failed_shards,
		e.scheduled_at,e.started_at,e.finished_at,CASE WHEN e.started_at IS NULL THEN 0 ELSE (EXTRACT(EPOCH FROM (COALESCE(e.finished_at,NOW())-e.started_at))*1000)::bigint END AS duration_ms,e.error_message AS error`).Scan(&item))
	if err != nil {
		return nil, err
	}
	if item.Id == 0 {
		return nil, permissionError("执行记录不存在或无权访问")
	}
	return &item, nil
}

func (s *Service) ExecutionDetail(ctx context.Context, id int64) (*jobmodel.ExecutionDetailOutput, error) {
	item, err := s.executionWithAccess(ctx, id)
	if err != nil {
		return nil, err
	}
	output := &jobmodel.ExecutionDetailOutput{ExecutionItem: *item, TriggerParams: json.RawMessage(`{}`), Result: json.RawMessage(`{}`), Shards: []jobmodel.ExecutionShardItem{}, Attempts: []jobmodel.ExecutionAttemptItem{}}
	var payload struct {
		TriggerParams *gjson.Json `json:"trigger_params"`
		Result        *gjson.Json `json:"result"`
	}
	if err = optionalScanError(dao.JobExecution.Ctx(ctx).Fields("trigger_params,result").Where(do.JobExecution{Id: id, TenantId: tenantIdFromContext(ctx)}).Scan(&payload)); err != nil {
		return nil, err
	}
	if payload.TriggerParams != nil {
		key, keyErr := jobpayload.Key(ctx)
		if keyErr != nil {
			return nil, keyErr
		}
		plainTriggerParams, _, decryptErr := jobpayload.DecryptJSONObject(key, tenantIdFromContext(ctx), item.JobId, jobpayload.PurposeTriggerParams, payload.TriggerParams.Map())
		if decryptErr != nil {
			return nil, decryptErr
		}
		output.TriggerParams = json.RawMessage(gjson.New(plainTriggerParams).MustToJson())
	}
	if payload.Result != nil {
		output.Result = json.RawMessage(payload.Result.MustToJson())
	}
	if err = dao.JobExecutionShard.Ctx(ctx).As("s").LeftJoin("agent_node a", "a.id=s.assigned_agent_id AND a.tenant_id=s.tenant_id").
		Fields("s.id,s.execution_id,s.shard_index,s.shard_total,s.status,s.current_attempt,s.assigned_agent_id AS agent_id,COALESCE(a.name,a.agent_id,'') AS agent_name,s.started_at,s.finished_at,s.error_message AS error").
		Where("s.tenant_id", tenantIdFromContext(ctx)).Where("s.execution_id", id).Where("s.deleted_at IS NULL").Order("s.shard_index ASC").Scan(&output.Shards); err != nil {
		return nil, err
	}
	err = dao.JobExecutionAttempt.Ctx(ctx).Fields(`id,execution_id,shard_id,agent_id,attempt_no,status,dispatched_at,started_at,finished_at,
		CASE WHEN started_at IS NULL THEN 0 ELSE (EXTRACT(EPOCH FROM (COALESCE(finished_at,NOW())-started_at))*1000)::bigint END AS duration_ms,error_message AS error`).
		Where("tenant_id", tenantIdFromContext(ctx)).Where("execution_id", id).Order("shard_id ASC,attempt_no ASC").Scan(&output.Attempts)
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
		return nil, permissionError("执行分片不存在或无权访问")
	}
	output := &jobmodel.ExecutionShardResultOutput{ShardId: row.Id, ShardIndex: row.ShardIndex, Status: row.Status, Result: json.RawMessage(`{}`)}
	if row.Result != nil {
		output.Result = json.RawMessage(row.Result.MustToJson())
	}
	return output, nil
}

func (s *Service) ExecutionCancel(ctx context.Context, input jobmodel.ExecutionActionInput) error {
	item, err := s.executionWithAccess(ctx, input.Id)
	if err != nil {
		return err
	}
	if item.Status == jobmodel.ExecutionStatusSucceeded || item.Status == jobmodel.ExecutionStatusFailed || item.Status == jobmodel.ExecutionStatusTimedOut || item.Status == jobmodel.ExecutionStatusCancelled || item.Status == jobmodel.ExecutionStatusSkipped {
		return businessError("执行已结束，不能取消")
	}
	tenantId := tenantIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).Where(do.JobExecutionAttempt{TenantId: tenantId, ExecutionId: input.Id}).WhereIn("status", []string{"queued", "dispatching"}).Data(do.JobExecutionAttempt{Status: jobmodel.ExecutionStatusCancelled, FinishedAt: gtime.Now(), ErrorMessage: input.Reason, UpdatedBy: input.OperatorId}).Update(); err != nil {
			return err
		}
		if _, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).Where(do.JobExecutionAttempt{TenantId: tenantId, ExecutionId: input.Id, Status: jobmodel.ExecutionStatusRunning}).Data(do.JobExecutionAttempt{Status: jobmodel.ExecutionStatusCancelling, ErrorMessage: input.Reason, UpdatedBy: input.OperatorId}).Update(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, `UPDATE job_execution_shard s
			SET status='cancelled',finished_at=NOW(),error_message=$3,updated_at=NOW()
			WHERE s.tenant_id=$1 AND s.execution_id=$2 AND s.status NOT IN ('succeeded','failed','timed_out','cancelled','skipped')
			AND NOT EXISTS (SELECT 1 FROM job_execution_attempt a WHERE a.tenant_id=s.tenant_id AND a.shard_id=s.id
				AND a.status IN ('running','cancelling') AND a.deleted_at IS NULL)
			AND s.deleted_at IS NULL`, tenantId, input.Id, input.Reason); err != nil {
			return err
		}
		active, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).Where(do.JobExecutionAttempt{TenantId: tenantId, ExecutionId: input.Id}).WhereIn("status", []string{jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}).Count()
		if err != nil {
			return err
		}
		if active > 0 {
			if _, err = tx.Model(dao.JobExecution.Table()).Ctx(txCtx).Where(do.JobExecution{Id: input.Id, TenantId: tenantId}).Data(do.JobExecution{
				Status: jobmodel.ExecutionStatusCancelling, ErrorMessage: input.Reason, UpdatedBy: input.OperatorId,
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
	item, err := s.executionWithAccess(ctx, input.Id)
	if err != nil {
		return nil, err
	}
	if item.Status != jobmodel.ExecutionStatusFailed && item.Status != jobmodel.ExecutionStatusTimedOut && item.Status != jobmodel.ExecutionStatusCancelled {
		return nil, businessError("只有失败、超时或已取消的执行可以手动重试")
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
		return 0, inputError("日志游标无效")
	}
	id, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || id < 0 {
		return 0, inputError("日志游标无效")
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
		input.Limit = 200
	}
	if input.Limit > 1000 {
		input.Limit = 1000
	}
	tenantId := tenantIdFromContext(ctx)
	var rows []struct {
		Id         int64  `json:"id"`
		Seq        int64  `json:"seq"`
		ShardIndex int    `json:"shard_index"`
		AttemptNo  int    `json:"attempt_no"`
		Stream     string `json:"stream"`
		Level      string `json:"level"`
		Content    string `json:"content"`
		LoggedAt   string `json:"logged_at"`
	}
	err = dao.JobLogChunk.Ctx(ctx).As("l").InnerJoin("job_execution_shard s", "s.id=l.shard_id AND s.tenant_id=l.tenant_id").InnerJoin("job_execution_attempt a", "a.id=l.attempt_id AND a.tenant_id=l.tenant_id").
		Fields("l.id,l.seq,s.shard_index,a.attempt_no,l.stream,l.level,l.content,l.logged_at").Where("l.tenant_id", tenantId).Where("l.execution_id", input.ExecutionId).Where("l.id > ?", cursor).Where("l.deleted_at IS NULL").Order("l.id ASC").Limit(input.Limit + 1).Scan(&rows)
	if err != nil {
		return nil, err
	}
	output := &jobmodel.ExecutionLogsOutput{Items: []jobmodel.ExecutionLogItem{}, Terminal: executionTerminal(item.Status)}
	if len(rows) > input.Limit {
		output.HasMore, rows = true, rows[:input.Limit]
	}
	for _, row := range rows {
		output.Items = append(output.Items, jobmodel.ExecutionLogItem{Seq: row.Seq, ShardIndex: row.ShardIndex, AttemptNo: row.AttemptNo, Stream: row.Stream, Level: row.Level, Content: row.Content, LoggedAt: row.LoggedAt})
		output.NextCursor = encodeLogCursor(row.Id)
	}
	if output.NextCursor == "" {
		output.NextCursor = input.Cursor
	}
	return output, nil
}

func executionTerminal(status string) bool {
	switch status {
	case jobmodel.ExecutionStatusSucceeded, jobmodel.ExecutionStatusFailed, jobmodel.ExecutionStatusTimedOut, jobmodel.ExecutionStatusCancelled, jobmodel.ExecutionStatusSkipped:
		return true
	default:
		return false
	}
}
