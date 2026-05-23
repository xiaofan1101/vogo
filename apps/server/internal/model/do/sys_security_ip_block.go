// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysSecurityIpBlock is the golang structure of table sys_security_ip_block for DAO operations like Where/Data.
type SysSecurityIpBlock struct {
	g.Meta    `orm:"table:sys_security_ip_block, do:true"`
	Id        any         //
	TenantId  any         //
	Ip        any         //
	Reason    any         //
	Source    any         //
	ExpiresAt *gtime.Time //
	Status    any         //
	CreatedBy any         //
	UpdatedBy any         //
	DeletedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
	DeletedAt *gtime.Time //
}
