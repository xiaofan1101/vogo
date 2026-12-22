// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobDefinition is the golang structure of table job_definition for DAO operations like Where/Data.
type JobDefinition struct {
	g.Meta               `orm:"table:job_definition, do:true"`
	Id                   any         //
	TenantId             any         //
	RuntimeEnvironmentId any         //
	DeptId               any         //
	Code                 any         //
	Name                 any         //
	Description          any         //
	ScheduleType         any         //
	CronExpression       any         //
	Timezone             any         //
	IntervalSeconds      any         //
	NextTriggerAt        *gtime.Time //
	MisfirePolicy        any         //
	HandlerType          any         //
	HandlerParams        *gjson.Json // 不加密的任务配置：Python、Go 任务是脚本名称、参数和加密参数名（secretParams），HTTP 任务是地址、方法、请求头、请求体和加密请求头名（secretHeaders）
	SecretParams         *gjson.Json // 填写人勾选加密的参数值（名称到值），用平台主密钥信封加密，绑定租户和任务编号；执行快照不存
	AgentSelector        *gjson.Json //
	RouteStrategy        any         //
	BlockStrategy        any         //
	TimeoutSeconds       any         //
	RetryCount           any         //
	RetryIntervalSeconds any         //
	ShardCount           any         //
	MaxConcurrency       any         //
	ApiTriggerEnabled    any         //
	Status               any         //
	Version              any         //
	LastTriggeredAt      *gtime.Time //
	CreatedBy            any         //
	UpdatedBy            any         //
	DeletedBy            any         //
	CreatedAt            *gtime.Time //
	UpdatedAt            *gtime.Time //
	DeletedAt            *gtime.Time //
	DeleteBatchId        any         // 所属主记录删除批次；独立删除为空
	ScheduleIssue        any         // 尚未解决的自动调度问题：延期、错过计划、配额不足、不可用或调度失败
	ScheduleIssueAt      *gtime.Time // 未触发的计划时间，成功调度或重设计划时清空
}
