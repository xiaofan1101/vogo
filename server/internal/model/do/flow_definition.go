// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowDefinition is the golang structure of table flow_definition for DAO operations like Where/Data.
type FlowDefinition struct {
	g.Meta             `orm:"table:flow_definition, do:true"`
	Id                 any         //
	TenantId           any         //
	Code               any         //
	Name               any         //
	Category           any         //
	Description        any         //
	Enabled            any         //
	Draft              *gjson.Json // 结构可变的表单字段及审批节点配置，发布时严格校验
	Revision           any         //
	PublishedVersionId any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	CreatedBy          any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	UpdatedBy          any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	CreatedAt          *gtime.Time //
	UpdatedAt          *gtime.Time //
}
