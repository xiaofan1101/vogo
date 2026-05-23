// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysSecurityAccountLock is the golang structure of table sys_security_account_lock for DAO operations like Where/Data.
type SysSecurityAccountLock struct {
	g.Meta    `orm:"table:sys_security_account_lock, do:true"`
	Id        any         //
	TenantId  any         //
	Username  any         //
	UserId    any         //
	Reason    any         //
	ExpiresAt *gtime.Time //
	Status    any         //
	CreatedBy any         //
	UpdatedBy any         //
	DeletedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
	DeletedAt *gtime.Time //
}
