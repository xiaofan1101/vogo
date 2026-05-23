// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AppConfig is the golang structure of table app_config for DAO operations like Where/Data.
type AppConfig struct {
	g.Meta      `orm:"table:app_config, do:true"`
	Id          any         //
	ConfigKey   any         //
	ConfigValue any         //
	ValueType   any         //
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
