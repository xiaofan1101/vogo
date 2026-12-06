// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// LogForwardCursor is the golang structure of table log_forward_cursor for DAO operations like Where/Data.
type LogForwardCursor struct {
	g.Meta    `orm:"table:log_forward_cursor, do:true"`
	TargetId  any         //
	TenantId  any         //
	LogType   any         //
	LastTime  *gtime.Time //
	LastId    any         //
	UpdatedAt *gtime.Time //
}
