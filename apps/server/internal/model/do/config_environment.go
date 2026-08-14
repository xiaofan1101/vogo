// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigEnvironment is the golang structure of table config_environment for DAO operations like Where/Data.
type ConfigEnvironment struct {
	g.Meta          `orm:"table:config_environment, do:true"`
	Id              any         //
	TenantId        any         //
	AppId           any         //
	Code            any         //
	Name            any         //
	RequireApproval any         // 发布是否必须由另一名管理员审批
	Status          any         //
	Sort            any         //
	CreatedBy       any         //
	UpdatedBy       any         //
	DeletedBy       any         //
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
	DeletedAt       *gtime.Time //
}
