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
	HandlerParams        *gjson.Json //
	AgentSelector        *gjson.Json //
	RouteStrategy        any         //
	BlockStrategy        any         //
	TimeoutSeconds       any         //
	RetryCount           any         //
	RetryIntervalSeconds any         //
	ShardCount           any         //
	MaxConcurrency       any         //
	ApiTriggerEnabled    any         //
	ApiTokenId           any         //
	ApiTokenHash         any         // API 触发 Bearer token 的 SHA-256 哈希，不保存明文凭证
	ApiRoleId            any         // 同租户 API 权限角色引用；失效或失联拒绝调用；0 仅用于迁移前旧凭证兼容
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
}
