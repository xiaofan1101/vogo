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
	Error         string `json:"error"`
}

type ExecutionListReq struct {
	g.Meta `path:"/executions" method:"get" tags:"任务中心" summary:"执行记录列表"`
	PageReq
	JobId       int64  `json:"jobId,string"`
	Status      string `json:"status" v:"in:queued,dispatching,running,succeeded,failed,timed_out,cancelling,cancelled,skipped"`
	TriggerType string `json:"triggerType" v:"in:cron,fixed_interval,fixed_delay,manual,api,parent,retry"`
	StartedFrom string `json:"startedFrom"`
	StartedTo   string `json:"startedTo"`
}

type ExecutionListRes struct {
	Items []ExecutionItem `json:"items"`
	Total int             `json:"total"`
}

type ExecutionDetailReq struct {
	g.Meta `path:"/executions/detail" method:"get" tags:"任务中心" summary:"执行记录详情"`
	Id     int64 `json:"id,string" v:"required#执行记录 ID 不能为空"`
}

type ExecutionShardItem struct {
	Id             int64  `json:"id,string"`
	ExecutionId    int64  `json:"executionId,string"`
	ShardIndex     int    `json:"shardIndex"`
	ShardTotal     int    `json:"shardTotal"`
	Status         string `json:"status"`
	CurrentAttempt int    `json:"currentAttempt"`
	AgentId        int64  `json:"agentId,string"`
	AgentName      string `json:"agentName"`
	StartedAt      string `json:"startedAt"`
	FinishedAt     string `json:"finishedAt"`
	Error          string `json:"error"`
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
	Error        string `json:"error"`
}

type ExecutionDetailRes struct {
	ExecutionItem
	TriggerParams map[string]any         `json:"triggerParams"`
	Result        map[string]any         `json:"result"`
	Shards        []ExecutionShardItem   `json:"shards"`
	Attempts      []ExecutionAttemptItem `json:"attempts"`
}

type ExecutionShardResultReq struct {
	g.Meta      `path:"/executions/shard-result" method:"get" tags:"任务中心" summary:"执行分片完整结果"`
	ExecutionId int64 `json:"executionId,string" v:"required#执行记录 ID 不能为空"`
	ShardId     int64 `json:"shardId,string" v:"required#分片 ID 不能为空"`
}

type ExecutionShardResultRes struct {
	ShardId    int64          `json:"shardId,string"`
	ShardIndex int            `json:"shardIndex"`
	Status     string         `json:"status"`
	Result     map[string]any `json:"result"`
}

type ExecutionCancelReq struct {
	g.Meta `path:"/executions/cancel" method:"post" tags:"任务中心" summary:"取消执行"`
	Id     int64  `json:"id,string" v:"required#执行记录 ID 不能为空"`
	Reason string `json:"reason"`
}

type ExecutionCancelRes = EmptyRes

type ExecutionRetryReq struct {
	g.Meta `path:"/executions/retry" method:"post" tags:"任务中心" summary:"重试执行"`
	Id     int64  `json:"id,string" v:"required#执行记录 ID 不能为空"`
	Reason string `json:"reason"`
}

type ExecutionRetryRes struct {
	ExecutionId int64 `json:"executionId,string"`
}

type ExecutionLogsReq struct {
	g.Meta      `path:"/executions/logs" method:"get" tags:"任务中心" summary:"增量读取执行日志"`
	ExecutionId int64  `json:"executionId,string" v:"required#执行记录 ID 不能为空"`
	Cursor      string `json:"cursor"`
	Limit       int    `json:"limit" d:"200" v:"min:1|max:1000"`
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
	NextCursor string             `json:"nextCursor"`
	HasMore    bool               `json:"hasMore"`
	Terminal   bool               `json:"terminal"`
}

type ExecutionLogStreamReq struct {
	g.Meta      `path:"/executions/logs/stream" method:"get" tags:"任务中心" summary:"订阅执行日志和状态变化" transaction:"service"`
	ExecutionId int64 `json:"executionId,string" v:"required#执行记录 ID 不能为空"`
}

type ExecutionLogStreamRes struct{}
