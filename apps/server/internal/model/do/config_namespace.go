// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigNamespace is the golang structure of table config_namespace for DAO operations like Where/Data.
type ConfigNamespace struct {
	g.Meta               `orm:"table:config_namespace, do:true"`
	Id                   any         //
	TenantId             any         //
	AppId                any         //
	ClusterId            any         //
	Name                 any         //
	Format               any         //
	IsPublic             any         // 是否允许同租户其他应用关联
	CurrentReleaseId     any         //
	CurrentGrayReleaseId any         //
	DraftVersion         any         //
	Status               any         //
	Remark               any         //
	CreatedBy            any         //
	UpdatedBy            any         //
	DeletedBy            any         //
	CreatedAt            *gtime.Time //
	UpdatedAt            *gtime.Time //
	DeletedAt            *gtime.Time //
}
