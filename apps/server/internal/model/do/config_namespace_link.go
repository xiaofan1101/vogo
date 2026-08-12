// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigNamespaceLink is the golang structure of table config_namespace_link for DAO operations like Where/Data.
type ConfigNamespaceLink struct {
	g.Meta            `orm:"table:config_namespace_link, do:true"`
	Id                any         //
	TenantId          any         //
	TargetClusterId   any         //
	SourceNamespaceId any         //
	NamespaceName     any         //
	Status            any         //
	CreatedBy         any         //
	UpdatedBy         any         //
	DeletedBy         any         //
	CreatedAt         *gtime.Time //
	UpdatedAt         *gtime.Time //
	DeletedAt         *gtime.Time //
}
