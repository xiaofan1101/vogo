// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigItem is the golang structure of table config_item for DAO operations like Where/Data.
type ConfigItem struct {
	g.Meta      `orm:"table:config_item, do:true"`
	Id          any         //
	TenantId    any         //
	NamespaceId any         //
	Key         any         //
	Value       any         //
	ValueType   any         //
	IsSecret    any         // 配置值是否加密存储并在管理端遮蔽
	Status      any         //
	Sort        any         //
	Remark      any         //
	CreatedBy   any         //
	UpdatedBy   any         //
	DeletedBy   any         //
	CreatedAt   *gtime.Time //
	UpdatedAt   *gtime.Time //
	DeletedAt   *gtime.Time //
}
