// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowDelegation is the golang structure of table flow_delegation for DAO operations like Where/Data.
type FlowDelegation struct {
	g.Meta     `orm:"table:flow_delegation, do:true"`
	Id         any         //
	TenantId   any         //
	UserId     any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	DelegateId any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	StartsAt   *gtime.Time //
	EndsAt     *gtime.Time //
	Enabled    any         //
	Revision   any         //
	UpdatedAt  *gtime.Time //
}
