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
	Status         any         // running 进行中、returned 已退回、blocked 停在异常、approved 已通过、rejected 已拒绝、withdrawn 发起人撤回、cancelled 被终止（管理员终止、退回逾期、恢复备份）
	StepIndex      any         //
	Round          any         //
	Revision       any         //
	FormData       *gjson.Json //
	ConfigSnapshot *gjson.Json // 不可变流程版本快照，历史查询不依赖配置对象
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
	EndedAt        *gtime.Time // 终态默认保留180天，按租户每批最多100条联动清理任务和事件
	ResubmitBy     *gtime.Time // 退回后最晚重新提交时间，逾期由巡检终止；只在已退回时有值，NULL 表示没有期限
}
