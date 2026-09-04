// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberGroupMenu is the golang structure for table tenant_member_group_menu.
type TenantMemberGroupMenu struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	GroupId   int64       `json:"group_id"   orm:"group_id"   description:""`
	MenuId    int64       `json:"menu_id"    orm:"menu_id"    description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
}
