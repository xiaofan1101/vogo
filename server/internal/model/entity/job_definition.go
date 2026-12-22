// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobDefinition is the golang structure for table job_definition.
type JobDefinition struct {
	Id                   int64       `json:"id"                     orm:"id"                     description:""`
	TenantId             string      `json:"tenant_id"              orm:"tenant_id"              description:""`
	RuntimeEnvironmentId int64       `json:"runtime_environment_id" orm:"runtime_environment_id" description:""`
	DeptId               int64       `json:"dept_id"                orm:"dept_id"                description:""`
	Code                 string      `json:"code"                   orm:"code"                   description:""`
	Name                 string      `json:"name"                   orm:"name"                   description:""`
	Description          string      `json:"description"            orm:"description"            description:""`
	ScheduleType         string      `json:"schedule_type"          orm:"schedule_type"          description:""`
	CronExpression       string      `json:"cron_expression"        orm:"cron_expression"        description:""`
	Timezone             string      `json:"timezone"               orm:"timezone"               description:""`
	IntervalSeconds      int         `json:"interval_seconds"       orm:"interval_seconds"       description:""`
	NextTriggerAt        *gtime.Time `json:"next_trigger_at"        orm:"next_trigger_at"        description:""`
	MisfirePolicy        string      `json:"misfire_policy"         orm:"misfire_policy"         description:""`
	HandlerType          string      `json:"handler_type"           orm:"handler_type"           description:""`
	HandlerParams        *gjson.Json `json:"handler_params"         orm:"handler_params"         description:"不加密的任务配置：Python、Go 任务是脚本名称、参数和加密参数名（secretParams），HTTP 任务是地址、方法、请求头、请求体和加密请求头名（secretHeaders）"`
	SecretParams         *gjson.Json `json:"secret_params"          orm:"secret_params"          description:"填写人勾选加密的参数值（名称到值），用平台主密钥信封加密，绑定租户和任务编号；执行快照不存"`
	AgentSelector        *gjson.Json `json:"agent_selector"         orm:"agent_selector"         description:""`
	RouteStrategy        string      `json:"route_strategy"         orm:"route_strategy"         description:""`
	BlockStrategy        string      `json:"block_strategy"         orm:"block_strategy"         description:""`
	TimeoutSeconds       int         `json:"timeout_seconds"        orm:"timeout_seconds"        description:""`
	RetryCount           int         `json:"retry_count"            orm:"retry_count"            description:""`
	RetryIntervalSeconds int         `json:"retry_interval_seconds" orm:"retry_interval_seconds" description:""`
	ShardCount           int         `json:"shard_count"            orm:"shard_count"            description:""`
	MaxConcurrency       int         `json:"max_concurrency"        orm:"max_concurrency"        description:""`
	ApiTriggerEnabled    bool        `json:"api_trigger_enabled"    orm:"api_trigger_enabled"    description:""`
	Status               string      `json:"status"                 orm:"status"                 description:""`
	Version              int64       `json:"version"                orm:"version"                description:""`
	LastTriggeredAt      *gtime.Time `json:"last_triggered_at"      orm:"last_triggered_at"      description:""`
	CreatedBy            int64       `json:"created_by"             orm:"created_by"             description:""`
	UpdatedBy            int64       `json:"updated_by"             orm:"updated_by"             description:""`
	DeletedBy            int64       `json:"deleted_by"             orm:"deleted_by"             description:""`
	CreatedAt            *gtime.Time `json:"created_at"             orm:"created_at"             description:""`
	UpdatedAt            *gtime.Time `json:"updated_at"             orm:"updated_at"             description:""`
	DeletedAt            *gtime.Time `json:"deleted_at"             orm:"deleted_at"             description:""`
	DeleteBatchId        int64       `json:"delete_batch_id"        orm:"delete_batch_id"        description:"所属主记录删除批次；独立删除为空"`
	ScheduleIssue        string      `json:"schedule_issue"         orm:"schedule_issue"         description:"尚未解决的自动调度问题：延期、错过计划、配额不足、不可用或调度失败"`
	ScheduleIssueAt      *gtime.Time `json:"schedule_issue_at"      orm:"schedule_issue_at"      description:"未触发的计划时间，成功调度或重设计划时清空"`
}
