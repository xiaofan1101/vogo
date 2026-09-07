// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowVersion is the golang structure of table flow_version for DAO operations like Where/Data.
type FlowVersion struct {
	g.Meta       `orm:"table:flow_version, do:true"`
	Id           any         //
	TenantId     any         //
	DefinitionId any         // 同租户强关系，写入时验证，随父记录清理
	Version      any         //
	Name         any         //
	Category     any         //
	Config       *gjson.Json //
	CreatedBy    any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	CreatedAt    *gtime.Time //
}
