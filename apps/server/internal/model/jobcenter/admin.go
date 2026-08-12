package jobcenter

import "encoding/json"

type PageInput struct {
	Page     int
	PageSize int
}

type OverviewOutput struct {
	JobCount              int
	EnabledJobCount       int
	AgentCount            int
	OnlineAgentCount      int
	RunningExecutionCount int
	TodayExecutionCount   int
	TodaySuccessCount     int
	TodayFailedCount      int
}

type ExecutorGroupListInput struct {
	PageInput
	Keyword string
	Status  string
}

type ExecutorGroupItem struct {
	Id               int64
	Code             string
	Name             string
	Description      string
	Status           string
	RouteStrategy    string
	BlockStrategy    string
	MaxConcurrency   int
	TrustedExecution bool
	AgentCount       int
	OnlineAgentCount int
	UpdatedAt        string
}

type ExecutorGroupListOutput struct {
	Items []ExecutorGroupItem
	Total int
}

type ExecutorGroupOption struct {
	Id               int64
	Code             string
	Name             string
	TrustedExecution bool
}

type ExecutorGroupSaveInput struct {
	Id               int64
	Code             string
	Name             string
	Description      string
	RouteStrategy    string
	BlockStrategy    string
	MaxConcurrency   int
	TrustedExecution bool
	Enabled          bool
}

type AgentListInput struct {
	PageInput
	Keyword string
	GroupId int64
	Status  string
}

type AgentItem struct {
	Id             int64
	GroupId        int64
	GroupName      string
	AgentId        string
	Name           string
	Hostname       string
	Ip             string
	Version        string
	Os             string
	Arch           string
	Status         string
	TotalSlots     int
	AvailableSlots int
	LastSeenAt     string
	UpdatedAt      string
}

type AgentListOutput struct {
	Items []AgentItem
	Total int
}

type AgentCredentialInput struct {
	Id      int64
	GroupId int64
	AgentId string
	Name    string
}

type CredentialOutput struct {
	Id        int64
	TokenId   string
	Token     string
	CreatedAt string
	ExpiresAt string
}

type AgentStatusInput struct {
	Id      int64
	Enabled bool
}

type AgentDrainInput struct {
	Id       int64
	Draining bool
}

type JobListInput struct {
	PageInput
	Keyword      string
	GroupId      int64
	Status       string
	ScheduleType string
}

type JobItem struct {
	Id                int64
	GroupId           int64
	GroupName         string
	Code              string
	Name              string
	ScheduleType      string
	CronExpression    string
	Timezone          string
	IntervalSeconds   int
	HandlerType       string
	HandlerName       string
	RouteStrategy     string
	BlockStrategy     string
	ApiTriggerEnabled bool
	Status            string
	NextTriggerAt     string
	LastTriggeredAt   string
	UpdatedAt         string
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

type JobSaveInput struct {
	Id                   int64
	GroupId              int64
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
	HandlerName          string
	HandlerParams        map[string]any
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

type JobDetailOutput struct {
	JobSaveInput
	Status    string
	CreatedAt string
	UpdatedAt string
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
	ExecutionId int64
}

type ExecutionListInput struct {
	PageInput
	JobId       int64
	Status      string
	TriggerType string
	StartedFrom string
	StartedTo   string
}

type ExecutionItem struct {
	Id            int64
	JobId         int64
	JobCode       string
	JobName       string
	HandlerType   string
	TriggerType   string
	Status        string
	Progress      int
	TotalShards   int
	SuccessShards int
	FailedShards  int
	ScheduledAt   string
	StartedAt     string
	FinishedAt    string
	DurationMs    int64
	Error         string
}

type ExecutionListOutput struct {
	Items []ExecutionItem
	Total int
}

type ExecutionShardItem struct {
	Id             int64
	ExecutionId    int64
	ShardIndex     int
	ShardTotal     int
	Status         string
	CurrentAttempt int
	AgentId        int64
	AgentName      string
	StartedAt      string
	FinishedAt     string
	Error          string
}

type ExecutionAttemptItem struct {
	Id           int64
	ExecutionId  int64
	ShardId      int64
	AgentId      int64
	AttemptNo    int
	Status       string
	DispatchedAt string
	StartedAt    string
	FinishedAt   string
	DurationMs   int64
	Error        string
}

type ExecutionDetailOutput struct {
	ExecutionItem
	TriggerParams json.RawMessage
	Result        json.RawMessage
	Shards        []ExecutionShardItem
	Attempts      []ExecutionAttemptItem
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

type AlertRuleItem struct {
	Id              int64
	Name            string
	JobId           int64
	JobName         string
	EventTypes      []string
	Channels        []string
	Receivers       []string
	CooldownSeconds int
	Status          string
	UpdatedAt       string
}

type AlertRuleListOutput struct {
	Items []AlertRuleItem
	Total int
}

type AlertRuleSaveInput struct {
	Id              int64
	Name            string
	JobId           int64
	EventTypes      []string
	Channels        []string
	Receivers       []string
	CooldownSeconds int
	Enabled         bool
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
	Items []AlertEventItem
	Total int
}
