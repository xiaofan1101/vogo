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
	ExecutorGroupId      any         //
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
	HandlerName          any         //
	HandlerParams        *gjson.Json //
	RouteStrategy        any         //
	BlockStrategy        any         //
	TimeoutSeconds       any         //
	RetryCount           any         //
	RetryIntervalSeconds any         //
	ShardCount           any         //
	MaxConcurrency       any         //
	ApiTriggerEnabled    any         //
	ApiTokenId           any         //
	ApiTokenHash         any         //
	Status               any         //
	Version              any         //
	LastTriggeredAt      *gtime.Time //
	CreatedBy            any         //
	UpdatedBy            any         //
	DeletedBy            any         //
	CreatedAt            *gtime.Time //
	UpdatedAt            *gtime.Time //
	DeletedAt            *gtime.Time //
}
