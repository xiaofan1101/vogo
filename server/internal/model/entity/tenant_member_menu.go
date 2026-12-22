// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberMenu is the golang structure for table tenant_member_menu.
type TenantMemberMenu struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	Pid           int64       `json:"pid"             orm:"pid"             description:""`
	Name          string      `json:"name"            orm:"name"            description:""`
	Path          string      `json:"path"            orm:"path"            description:""`
	Icon          string      `json:"icon"            orm:"icon"            description:""`
	MenuType      string      `json:"menu_type"       orm:"menu_type"       description:""`
	External      bool        `json:"external"        orm:"external"        description:""`
	Status        int         `json:"status"          orm:"status"          description:""`
	Sort          int         `json:"sort"            orm:"sort"            description:""`
	Remark        string      `json:"remark"          orm:"remark"          description:""`
	CreatedBy     int64       `json:"created_by"      orm:"created_by"      description:""`
	UpdatedBy     int64       `json:"updated_by"      orm:"updated_by"      description:""`
	DeletedBy     int64       `json:"deleted_by"      orm:"deleted_by"      description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
	DeletedAt     *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:""`
	DeleteBatchId int64       `json:"delete_batch_id" orm:"delete_batch_id" description:"当前会员菜单软删除批次，用于恢复同批次分组授权"`
}
