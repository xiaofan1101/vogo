// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysSecurityIpBlock is the golang structure for table sys_security_ip_block.
type SysSecurityIpBlock struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Ip        string      `json:"ip"         orm:"ip"         description:""`
	Reason    string      `json:"reason"     orm:"reason"     description:""`
	Source    string      `json:"source"     orm:"source"     description:""`
	ExpiresAt *gtime.Time `json:"expires_at" orm:"expires_at" description:""`
	Status    int         `json:"status"     orm:"status"     description:""`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:""`
	UpdatedBy int64       `json:"updated_by" orm:"updated_by" description:""`
	DeletedBy int64       `json:"deleted_by" orm:"deleted_by" description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
	DeletedAt *gtime.Time `json:"deleted_at" orm:"deleted_at" description:""`
}
