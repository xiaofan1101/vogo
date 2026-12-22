// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
)

// FlowDefinitionRole is the golang structure of table flow_definition_role for DAO operations like Where/Data.
type FlowDefinitionRole struct {
	g.Meta       `orm:"table:flow_definition_role, do:true"`
	Id           any //
	TenantId     any //
	DefinitionId any // 同租户强关系，写入时验证，随父记录清理
	RoleId       any // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
}
