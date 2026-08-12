package jobcenter

import (
	"encoding/json"
	"time"
)

type ExecutorGroupRow struct {
	Id               int64
	TenantId         string
	Code             string
	Name             string
	RouteStrategy    string
	BlockStrategy    string
	MaxConcurrency   int
	TrustedExecution bool
	Status           string
}

type AgentRow struct {
	Id              int64
	TenantId        string
	ExecutorGroupId int64
	AgentId         string
	TokenId         string
	SecretHash      string
	Status          string
	TotalSlots      int
	AvailableSlots  int
	LastSeenAt      *time.Time
}

type JobDefinitionRow struct {
	Id                   int64
	TenantId             string
	ExecutorGroupId      int64
	DeptId               int64
	Code                 string
	Name                 string
	ScheduleType         string
	CronExpression       string
	Timezone             string
	IntervalSeconds      int
	NextTriggerAt        *time.Time
	MisfirePolicy        string
	HandlerType          string
	HandlerName          string
	HandlerParams        json.RawMessage
	RouteStrategy        string
	BlockStrategy        string
	TimeoutSeconds       int
	RetryCount           int
	RetryIntervalSeconds int
	ShardCount           int
	MaxConcurrency       int
	ApiTriggerEnabled    bool
	ApiTokenId           string
	ApiTokenHash         string
	Status               string
	Version              int64
}

type ExecutionRow struct {
	Id                int64
	TenantId          string
	JobId             int64
	ExecutorGroupId   int64
	ParentExecutionId int64
	TriggerType       string
	TriggerKey        string
	Status            string
	TriggerParams     json.RawMessage
	Result            json.RawMessage
	Progress          int
	TotalShards       int
	SuccessShards     int
	FailedShards      int
}

type ExecutionShardRow struct {
	Id               int64
	TenantId         string
	ExecutionId      int64
	ShardIndex       int
	ShardTotal       int
	PreferredAgentId int64
	AssignedAgentId  int64
	Status           string
	CurrentAttempt   int
}

type ExecutionAttemptRow struct {
	Id             int64
	TenantId       string
	ExecutionId    int64
	ShardId        int64
	AttemptNo      int
	AgentId        int64
	Status         string
	AvailableAt    time.Time
	LeaseToken     int64
	LeaseExpiresAt *time.Time
	Retryable      bool
}

type LogChunkRow struct {
	Id          int64
	TenantId    string
	ExecutionId int64
	ShardId     int64
	AttemptId   int64
	Seq         int64
	Stream      string
	Level       string
	Content     string
	LoggedAt    time.Time
}
