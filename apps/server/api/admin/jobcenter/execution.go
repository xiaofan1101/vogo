package jobcenter

import "github.com/gogf/gf/v2/frame/g"

type ExecutionItem struct {
	Id            int64  `json:"id,string"`
	JobId         int64  `json:"jobId,string"`
	JobCode       string `json:"jobCode"`
	JobName       string `json:"jobName"`
	HandlerType   string `json:"handlerType"`
	TriggerType   string `json:"triggerType"`
	Status        string `json:"status"`
	Progress      int    `json:"progress"`
	TotalShards   int    `json:"totalShards"`
	SuccessShards int    `json:"successShards"`
	FailedShards  int    `json:"failedShards"`
	ScheduledAt   string `json:"scheduledAt"`
	StartedAt     string `json:"startedAt"`
	FinishedAt    string `json:"finishedAt"`
	DurationMs    int64  `json:"durationMs"`
	Error         string `json:"error" dc:"错误信息，最多返回前 512 个字符"`
}

type ExecutionListReq struct {
	g.Meta `path:"/executions" method:"get" tags:"任务中心" summary:"执行记录列表"`
	PageReq
	JobId       int64  `json:"jobId,string"`
	Status      string `json:"status" v:"in:queued,dispatching,running,succeeded,failed,timed_out,cancelling,cancelled,skipped#common.status_invalid"`
	TriggerType string `json:"triggerType" v:"in:cron,fixed_interval,fixed_delay,manual,api,parent,retry#job.trigger_type_invalid"`
	StartedFrom string `json:"startedFrom" v:"max-length:40#common.created_from_invalid"`
	StartedTo   string `json:"startedTo" v:"max-length:40#common.created_to_invalid"`
	ExactTotal  bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type ExecutionListRes struct {
	Items       []ExecutionItem `json:"items"`
	Total       int             `json:"total"`
	TotalCapped bool            `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

type ExecutionDetailReq struct {
	g.Meta `path:"/executions/detail" method:"get" tags:"任务中心" summary:"执行记录详情"`
	Id     int64 `json:"id,string" v:"required#job.execution_id_required"`
}

type ExecutionShardItem struct {
	Id             int64  `json:"id,string"`
	ExecutionId    int64  `json:"executionId,string"`
	ShardIndex     int    `json:"shardIndex"`
	ShardTotal     int    `json:"shardTotal"`
	Status         string `json:"status"`
	CurrentAttempt int    `json:"currentAttempt"`
	AttemptCount   int    `json:"attemptCount" dc:"该分片的尝试总数；详情只返回每个分片最近 3 次尝试，全部尝试按分片分页读取"`
	AgentId        int64  `json:"agentId,string"`
	AgentName      string `json:"agentName"`
	StartedAt      string `json:"startedAt"`
	FinishedAt     string `json:"finishedAt"`
	Error          string `json:"error" dc:"错误信息，最多返回前 512 个字符"`
}

type ExecutionAttemptItem struct {
	Id           int64  `json:"id,string"`
	ExecutionId  int64  `json:"executionId,string"`
	ShardId      int64  `json:"shardId,string"`
	AgentId      int64  `json:"agentId,string"`
	AttemptNo    int    `json:"attemptNo"`
	Status       string `json:"status"`
	DispatchedAt string `json:"dispatchedAt"`
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt"`
	DurationMs   int64  `json:"durationMs"`
	Error        string `json:"error" dc:"错误信息，最多返回前 512 个字符"`
}

type ExecutionDetailRes struct {
	ExecutionItem
	TriggerParams map[string]any         `json:"triggerParams"`
	Result        map[string]any         `json:"result"`
	Shards        []ExecutionShardItem   `json:"shards"`
	Attempts      []ExecutionAttemptItem `json:"attempts" dc:"每个分片最近 3 次尝试，按分片、尝试序号升序；全部尝试通过分片尝试接口分页读取"`
}

type ExecutionShardAttemptsReq struct {
	g.Meta `path:"/executions/shard-attempts" method:"get" tags:"任务中心" summary:"分页读取分片的全部执行尝试"`
	PageReq
	ExecutionId int64 `json:"executionId,string" v:"required#job.execution_id_required"`
	ShardId     int64 `json:"shardId,string" v:"required#job.shard_id_required"`
}

type ExecutionShardAttemptsRes struct {
	Items []ExecutionAttemptItem `json:"items" dc:"按尝试序号升序"`
	Total int                    `json:"total"`
}

type ExecutionShardResultReq struct {
	g.Meta      `path:"/executions/shard-result" method:"get" tags:"任务中心" summary:"执行分片完整结果"`
	ExecutionId int64 `json:"executionId,string" v:"required#job.execution_id_required"`
	ShardId     int64 `json:"shardId,string" v:"required#job.shard_id_required"`
}

type ExecutionShardResultRes struct {
	ShardId    int64          `json:"shardId,string"`
	ShardIndex int            `json:"shardIndex"`
	Status     string         `json:"status"`
	Result     map[string]any `json:"result"`
}

type ExecutionCancelReq struct {
	g.Meta `path:"/executions/cancel" method:"post" tags:"任务中心" summary:"取消执行"`
	Id     int64  `json:"id,string" v:"required#job.execution_id_required"`
	Reason string `json:"reason" v:"max-length:500#job.cancel_reason_too_long" dc:"写入执行及其未结束的分片、尝试的错误信息"`
}

type ExecutionCancelRes = EmptyRes

type ExecutionRetryReq struct {
	g.Meta `path:"/executions/retry" method:"post" tags:"任务中心" summary:"重试执行"`
	Id     int64  `json:"id,string" v:"required#job.execution_id_required"`
	Reason string `json:"reason" v:"max-length:500#job.retry_reason_too_long" dc:"写入新执行的触发参数"`
}

type ExecutionRetryRes struct {
	ExecutionId int64 `json:"executionId,string"`
}

type ExecutionLogsReq struct {
	g.Meta      `path:"/executions/logs" method:"get" tags:"任务中心" summary:"增量读取执行日志"`
	ExecutionId int64  `json:"executionId,string" v:"required#job.execution_id_required"`
	Cursor      string `json:"cursor" v:"max-length:64#job.log_cursor_invalid"`
	Limit       int    `json:"limit" d:"200" v:"min:1|max:1000#common.page_size_too_small|common.page_size_max_1000" dc:"本页最多条数；本页日志内容累计超过 1 MiB 时提前结束并返回 hasMore"`
}

type ExecutionLogItem struct {
	Seq        int64  `json:"seq,string"`
	ShardIndex int    `json:"shardIndex"`
	AttemptNo  int    `json:"attemptNo"`
	Stream     string `json:"stream"`
	Level      string `json:"level"`
	Content    string `json:"content"`
	LoggedAt   string `json:"loggedAt"`
}

type ExecutionLogsRes struct {
	Items      []ExecutionLogItem `json:"items"`
	NextCursor string             `json:"nextCursor" dc:"下一页游标；没有新日志时返回请求时的游标"`
	HasMore    bool               `json:"hasMore" dc:"本页因条数或字节上限提前结束，按 nextCursor 可继续读取"`
	Terminal   bool               `json:"terminal"`
}

type ExecutionLogStreamReq struct {
	g.Meta      `path:"/executions/logs/stream" method:"get" tags:"任务中心" summary:"订阅执行日志和状态变化" transaction:"service"`
	ExecutionId int64 `json:"executionId,string" v:"required#job.execution_id_required"`
}

type ExecutionLogStreamRes struct{}
