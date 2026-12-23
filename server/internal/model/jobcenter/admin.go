package jobcenter

import (
	"encoding/json"
	"vogo-agent-scriptspec"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/model"
)

type PageInput struct {
	Page     int
	PageSize int
}

type TaskEnvironmentOption struct {
	Id        int64
	Code      string
	Name      string
	IsDefault bool
}

type TaskAgentConfigurationListInput struct {
	Filters string
	PageInput
	EnvironmentId int64
	Status        string
}

type TaskAgentConfigurationItem struct {
	model.AuditInfo
	Id              int64
	EnvironmentId   int64
	EnvironmentCode string
	EnvironmentName string
	RouteStrategy   string
	BlockStrategy   string
	MaxConcurrency  int
	Settings        map[string]any
	Revision        int64
	Status          string
}

type TaskAgentConfigurationListOutput struct {
	Items []TaskAgentConfigurationItem
	Total int
}

type TaskAgentConfigurationUpdateInput struct {
	Id             int64
	RouteStrategy  string
	BlockStrategy  string
	MaxConcurrency int
	Settings       map[string]any
}

type ExecutionBucket struct {
	From     string
	To       string
	Total    int
	Abnormal int
}

type FailureRank struct {
	JobId    int64
	JobName  string
	Failures int
}

type OverviewOutput struct {
	TodayFrom             string
	TodayTo               string
	QueuedExecutionCount  int
	TodayTimedOutCount    int
	Trend                 []ExecutionBucket
	FailureRanking        []FailureRank
	JobCount              int
	EnabledJobCount       int
	AgentCount            int
	OnlineAgentCount      int
	RunningExecutionCount int
	TodayExecutionCount   int
	TodaySuccessCount     int
	TodayFailedCount      int
}

type JobListInput struct {
	Filters string
	PageInput
	Keyword       string
	EnvironmentId int64
	Status        string
	ScheduleType  string
}

type JobItem struct {
	ScheduleIssue       string
	ScheduleIssueAt     *gtime.Time
	LastExecutionStatus string
	LastSuccessAt       *gtime.Time
	model.AuditInfo
	Id                int64
	EnvironmentId     int64
	EnvironmentName   string
	Code              string
	Name              string
	ScheduleType      string
	CronExpression    string
	Timezone          string
	IntervalSeconds   int
	HandlerType       string
	RouteStrategy     string
	BlockStrategy     string
	ApiTriggerEnabled bool
	Status            string
	NextTriggerAt     *gtime.Time
	LastTriggeredAt   *gtime.Time
}

type JobListOutput struct {
	Items []JobItem
	Total int
}

type JobOption struct {
	Id   int64
	Code string
	Name string
}

type JobDependencyInput struct {
	JobId     int64
	Condition string
}

type JobCreateInput struct {
	EnvironmentId        int64
	AgentSelector        map[string]string
	DeptId               int64
	Code                 string
	Name                 string
	Description          string
	ScheduleType         string
	CronExpression       string
	Timezone             string
	IntervalSeconds      int
	MisfirePolicy        string
	HandlerType          string
	HandlerParams        map[string]any
	SecretParams         []JobSecretParamInput
	RouteStrategy        string
	BlockStrategy        string
	TimeoutSeconds       int
	RetryCount           int
	RetryIntervalSeconds int
	ShardCount           int
	MaxConcurrency       int
	Dependencies         []JobDependencyInput
	ApiTriggerEnabled    bool
	Enabled              bool
}

type JobUpdateInput struct {
	Id int64
	JobCreateInput
}

// JobSecretParamInput 是一个勾选了加密的参数；Value 为 nil 表示沿用已保存的值。
type JobSecretParamInput struct {
	Name  string
	Value *string
}

type JobDetailOutput struct {
	JobUpdateInput
	// SavedSecretParams 是已保存值的加密参数名，值不返回。
	SavedSecretParams []string
	Status            string
	CreatedAt         string
	UpdatedAt         string
}

type JobTriggerInput struct {
	Id         int64
	RequestId  string
	Params     map[string]any
	Source     string
	ParentId   int64
	OperatorId int64
}

type JobTriggerOutput struct {
	Reused      bool
	ExecutionId int64
}

type ExecutionListInput struct {
	ExecutionId int64
	CreatedFrom string
	CreatedTo   string
	PageInput
	JobId       int64
	Status      string
	TriggerType string
	StartedFrom string
	StartedTo   string
}

type ExecutionItem struct {
	CanRetry          bool
	ParentExecutionId int64
	CreatedAt         *gtime.Time
	QueuedMs          int64
	Id                int64
	JobId             int64
	JobCode           string
	JobName           string
	HandlerType       string
	TriggerType       string
	Status            string
	Progress          int
	TotalShards       int
	SuccessShards     int
	FailedShards      int
	ScheduledAt       *gtime.Time
	StartedAt         *gtime.Time
	FinishedAt        *gtime.Time
	DurationMs        int64
	Error             string
}

type ExecutionListOutput struct {
	Items       []ExecutionItem
	Total       int
	TotalCapped bool
}

type ExecutionShardItem struct {
	Id             int64
	ExecutionId    int64
	ShardIndex     int
	ShardTotal     int
	Status         string
	CurrentAttempt int
	// AttemptCount 是该分片未删除的尝试总数；详情只带最近几次尝试，其余按分片分页读取。
	AttemptCount int
	AgentId      int64
	AgentName    string
	StartedAt    *gtime.Time
	FinishedAt   *gtime.Time
	Error        string
}

type ExecutionAttemptItem struct {
	Id           int64
	ExecutionId  int64
	ShardId      int64
	AgentId      int64
	AttemptNo    int
	Status       string
	DispatchedAt *gtime.Time
	StartedAt    *gtime.Time
	FinishedAt   *gtime.Time
	DurationMs   int64
	Error        string
}

// OfflineAgent 是一个心跳超时的 Agent 节点。
type OfflineAgent struct {
	Id              int64
	Name            string
	EnvironmentName string
	LastSeenAt      *gtime.Time
}

// QueueWait 是一次在排队的执行：从什么时候起可以领取、在哪个运行环境、有没有在线的 Agent 能接。
type QueueWait struct {
	Since           *gtime.Time
	EnvironmentName string
	HasAgent        bool
}

// NodeRunningItem 是分给一个 Task Agent 节点、还没有结束的一次执行尝试。
type NodeRunningItem struct {
	Id          int64
	ExecutionId int64
	JobName     string
	HandlerType string
	ShardIndex  int
	Status      string
	// StartedAt 是开始执行的时间，还没开始时是分发时间。
	StartedAt  *gtime.Time
	DurationMs int64
}

// NodeRunningInput 是运行中任务的查询条件；Keyword 匹配任务名称，或等于执行 ID。
type NodeRunningInput struct {
	PageInput
	NodeId  int64
	Keyword string
	Status  string
}

// NodeRunningOutput 是一个 Task Agent 节点的运行中任务。
type NodeRunningOutput struct {
	Items []NodeRunningItem
	// Total 是有权查看、符合筛选条件的总数；Hidden 是数据范围外、只计数不列出的，不受筛选影响。
	Total  int
	Hidden int
}

type ExecutionDetailOutput struct {
	ExecutionItem
	Result   json.RawMessage
	Shards   []ExecutionShardItem
	Attempts []ExecutionAttemptItem
}

type ExecutionShardAttemptsInput struct {
	PageInput
	ExecutionId int64
	ShardId     int64
}

type ExecutionShardAttemptsOutput struct {
	Items []ExecutionAttemptItem
	Total int
}

type ExecutionShardResultOutput struct {
	ShardId    int64
	ShardIndex int
	Status     string
	Result     json.RawMessage
}

type ExecutionActionInput struct {
	Id         int64
	Reason     string
	OperatorId int64
}

type ExecutionLogsInput struct {
	ExecutionId int64
	Cursor      string
	Limit       int
}

type ExecutionLogItem struct {
	Seq        int64
	ShardIndex int
	AttemptNo  int
	Stream     string
	Level      string
	Content    string
	LoggedAt   string
}

type ExecutionLogsOutput struct {
	Items      []ExecutionLogItem
	NextCursor string
	HasMore    bool
	Terminal   bool
}

type AlertRuleListInput struct {
	PageInput
	Keyword string
	JobId   int64
	Status  string
}

// AlertRuleBots 是机器人渠道选的告警机器人和另外私信的后台账号。
type AlertRuleBots struct {
	BotIds     []int64
	BotUserIds []int64
}

type AlertRuleItem struct {
	model.AuditInfo
	AlertRuleBots
	Id              int64
	Name            string
	JobId           int64
	JobName         string
	EventTypes      []string
	Channel         string
	Receivers       []string
	CooldownSeconds int
	Status          string
}

type AlertRuleListOutput struct {
	Items []AlertRuleItem
	Total int
}

type AlertRuleCreateInput struct {
	AlertRuleBots
	Name            string
	JobId           int64
	EventTypes      []string
	Channel         string
	Receivers       []string
	CooldownSeconds int
	Enabled         bool
}

type AlertRuleUpdateInput struct {
	Id int64
	AlertRuleCreateInput
}

type AlertEventListInput struct {
	PageInput
	RuleId      int64
	JobId       int64
	ExecutionId int64
	Channel     string
	Status      string
}

type AlertEventItem struct {
	Id           int64
	RuleId       int64
	RuleName     string
	JobId        int64
	JobCode      string
	JobName      string
	ExecutionId  int64
	EventType    string
	Channel      string
	Receiver     string
	Status       string
	RetryCount   int
	ScheduledAt  string
	SentAt       string
	ErrorMessage string
	CreatedAt    string
}

type AlertEventListOutput struct {
	Items       []AlertEventItem
	Total       int
	TotalCapped bool
}

// JobScriptItem 是运行环境里 Agent 报上来的一个内置脚本说明，AgentCount 是报了它的 Agent 数。
type JobScriptItem struct {
	Spec       scriptspec.Spec
	AgentCount int
}

// AgentMatchInput 只带匹配节点所需的信息，不包含 HTTP 请求或脚本参数值。
type AgentMatchInput struct {
	EnvironmentId int64
	HandlerType   string
	AgentSelector map[string]string
	Script        string
	ParamNames    []string
}
