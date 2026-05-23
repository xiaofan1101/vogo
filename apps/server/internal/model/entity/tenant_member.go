// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMember is the golang structure for table tenant_member.
type TenantMember struct {
	Id          int64       `json:"id"            orm:"id"            description:""`
	TenantId    string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	Username    string      `json:"username"      orm:"username"      description:""`
	Phone       string      `json:"phone"         orm:"phone"         description:""`
	Email       string      `json:"email"         orm:"email"         description:""`
	Password    string      `json:"password"      orm:"password"      description:""`
	Nickname    string      `json:"nickname"      orm:"nickname"      description:""`
	Avatar      string      `json:"avatar"        orm:"avatar"        description:""`
	Gender      int         `json:"gender"        orm:"gender"        description:""`
	LevelId     int64       `json:"level_id"      orm:"level_id"      description:""`
	Points      int64       `json:"points"        orm:"points"        description:""`
	Status      int         `json:"status"        orm:"status"        description:""`
	RegisterAt  *gtime.Time `json:"register_at"   orm:"register_at"   description:""`
	RegisterIp  string      `json:"register_ip"   orm:"register_ip"   description:""`
	LastLoginAt *gtime.Time `json:"last_login_at" orm:"last_login_at" description:""`
	Remark      string      `json:"remark"        orm:"remark"        description:""`
	CreatedBy   int64       `json:"created_by"    orm:"created_by"    description:""`
	UpdatedBy   int64       `json:"updated_by"    orm:"updated_by"    description:""`
	DeletedBy   int64       `json:"deleted_by"    orm:"deleted_by"    description:""`
	CreatedAt   *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
	UpdatedAt   *gtime.Time `json:"updated_at"    orm:"updated_at"    description:""`
	DeletedAt   *gtime.Time `json:"deleted_at"    orm:"deleted_at"    description:""`
}
