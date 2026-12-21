package execution

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	executionv1 "vogo/api/admin/jobcenter/execution/v1"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/utility/viewtime"
)

func toAPIExecutionAttemptItems(items []jobmodel.ExecutionAttemptItem) []executionv1.AttemptItem {
	attempts := make([]executionv1.AttemptItem, 0, len(items))
	for _, item := range items {
		attempts = append(attempts, executionv1.AttemptItem{Id: item.Id, ExecutionId: item.ExecutionId, ShardId: item.ShardId, AgentId: item.AgentId,
			AttemptNo: item.AttemptNo, Status: item.Status, DispatchedAt: viewtime.Format(item.DispatchedAt), StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt), DurationMs: item.DurationMs, Error: item.Error})
	}
	return attempts
}

const (
	// executionLogStreamHeartbeat 是执行日志推送的心跳间隔：每次心跳都复核一次会话，并让前端重新拉取一次日志。
	executionLogStreamHeartbeat = 10 * time.Second
	// executionLogSnapshotMinInterval 是同一条推送连接两次日志变化通知的最小间隔。多个 Agent 并行写日志时每秒会有十几次通知，
	// 前端每次都会读取详情和日志；合并后每个执行每秒最多推送一次，期间到达的通知在间隔结束时补推一次。
	executionLogSnapshotMinInterval = time.Second
)

// serveExecutionLogStream 持续推送执行日志变化，直到客户端断开或心跳复核发现会话失效（返回该错误，连接随之结束）。
// 推送只通知前端重新拉取，日志内容由按权限读取的日志接口返回；变化通知按 executionLogSnapshotMinInterval 合并。
func serveExecutionLogStream(ctx context.Context, r *ghttp.Request, events <-chan struct{}, interval time.Duration, validate func(context.Context) error) error {
	r.Response.Header().Set("Content-Type", "text/event-stream")
	r.Response.Header().Set("Cache-Control", "no-cache")
	r.Response.Header().Set("Connection", "keep-alive")
	r.Response.Header().Set("X-Accel-Buffering", "no")
	heartbeat := time.NewTicker(interval)
	defer heartbeat.Stop()
	deferred := time.NewTimer(executionLogSnapshotMinInterval)
	deferred.Stop()
	defer deferred.Stop()
	pending := false
	var lastSnapshot time.Time
	writeSnapshot := func() {
		r.Response.Write("event: snapshot\ndata: {}\n\n")
		r.Response.Flush()
		lastSnapshot = time.Now()
		if pending {
			pending = false
			deferred.Stop()
		}
	}
	writeSnapshot()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-events:
			if pending {
				continue
			}
			if wait := executionLogSnapshotMinInterval - time.Since(lastSnapshot); wait > 0 {
				pending = true
				deferred.Reset(wait)
				continue
			}
			writeSnapshot()
		case <-deferred.C:
			if pending {
				writeSnapshot()
			}
		case <-heartbeat.C:
			if err := validate(ctx); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			writeSnapshot()
		}
	}
}

func toAPIExecutionItem(item jobmodel.ExecutionItem) executionv1.Item {
	return executionv1.Item{CanRetry: item.CanRetry, ParentExecutionId: item.ParentExecutionId, CreatedAt: viewtime.Format(item.CreatedAt), QueuedMs: item.QueuedMs,
		Id: item.Id, JobId: item.JobId, JobCode: item.JobCode, JobName: item.JobName, HandlerType: item.HandlerType, TriggerType: item.TriggerType,
		Status: item.Status, Progress: item.Progress, TotalShards: item.TotalShards, SuccessShards: item.SuccessShards, FailedShards: item.FailedShards,
		ScheduledAt: viewtime.Format(item.ScheduledAt), StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt), DurationMs: item.DurationMs, Error: item.Error}
}

func decodeJSONMap(raw json.RawMessage) (map[string]any, error) {
	result := make(map[string]any)
	if len(raw) == 0 || string(raw) == "null" {
		return result, nil
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}
