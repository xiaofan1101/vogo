// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowTask is the golang structure of table flow_task for DAO operations like Where/Data.
type FlowTask struct {
	g.Meta         `orm:"table:flow_task, do:true"`
	Id             any         //
	TenantId       any         //
	InstanceId     any         // 同租户强关系，写入时验证，随父记录清理
	StepIndex      any         //
	StepName       any         //
	Round          any         //
	AssigneeId     any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	AssigneeName   any         //
	OriginalUserId any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	Kind           any         //
	Status         any         //
	DueAt          *gtime.Time //
	RemindedAt     *gtime.Time //
	CreatedAt      *gtime.Time //
	CompletedAt    *gtime.Time //
}
