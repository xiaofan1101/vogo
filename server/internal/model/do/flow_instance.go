// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowInstance is the golang structure of table flow_instance for DAO operations like Where/Data.
type FlowInstance struct {
	g.Meta         `orm:"table:flow_instance, do:true"`
	Id             any         //
	TenantId       any         //
	DefinitionId   any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	VersionId      any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	Version        any         //
	FlowName       any         //
	Number         any         //
	Title          any         //
	InitiatorId    any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	InitiatorName  any         //
	DeptId         any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	BusinessKey    any         //
	RequestKey     any         //
	RequestHash    any         //
	Priority       any         //
	Status         any         //
	StepIndex      any         //
	Round          any         //
	Revision       any         //
	FormData       *gjson.Json //
	ConfigSnapshot *gjson.Json // 不可变流程版本快照，历史查询不依赖配置对象
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
	EndedAt        *gtime.Time // 终态默认保留180天，按租户每批最多100条联动清理任务和事件
}
