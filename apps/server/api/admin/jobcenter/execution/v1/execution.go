package v1

type Item struct {
	CanRetry          bool   `json:"canRetry" dc:"是否可按当前任务定义重试"`
	ParentExecutionId int64  `json:"parentExecutionId,string,omitempty"`
	CreatedAt         string `json:"createdAt"`
	QueuedMs          int64  `json:"queuedMs" dc:"从创建到首次开始，未开始时计算到结束或当前时间，单位毫秒"`
	Id                int64  `json:"id,string"`
	JobId             int64  `json:"jobId,string"`
	JobCode           string `json:"jobCode"`
	JobName           string `json:"jobName"`
	HandlerType       string `json:"handlerType"`
	TriggerType       string `json:"triggerType"`
	Status            string `json:"status"`
	Progress          int    `json:"progress"`
	TotalShards       int    `json:"totalShards"`
	SuccessShards     int    `json:"successShards"`
	FailedShards      int    `json:"failedShards"`
	ScheduledAt       string `json:"scheduledAt"`
	StartedAt         string `json:"startedAt"`
	FinishedAt        string `json:"finishedAt"`
	DurationMs        int64  `json:"durationMs"`
	Error             string `json:"error" dc:"错误信息，最多返回前 512 个字符"`
}

type ShardItem struct {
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

type AttemptItem struct {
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

type LogItem struct {
	Seq        int64  `json:"seq,string"`
	ShardIndex int    `json:"shardIndex"`
	AttemptNo  int    `json:"attemptNo"`
	Stream     string `json:"stream"`
	Level      string `json:"level"`
	Content    string `json:"content"`
	LoggedAt   string `json:"loggedAt"`
}
