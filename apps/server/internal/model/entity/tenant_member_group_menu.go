// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberGroupMenu is the golang structure for table tenant_member_group_menu.
type TenantMemberGroupMenu struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	GroupId       int64       `json:"group_id"        orm:"group_id"        description:""`
	MenuId        int64       `json:"menu_id"         orm:"menu_id"         description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	DeletedBy     int64       `json:"deleted_by"      orm:"deleted_by"      description:"执行删除的后台用户 ID"`
	DeletedAt     *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:"软删除时间；NULL 表示有效菜单授权"`
	DeleteBatchId int64       `json:"delete_batch_id" orm:"delete_batch_id" description:"所属会员菜单删除批次；NULL 表示独立取消授权"`
}
