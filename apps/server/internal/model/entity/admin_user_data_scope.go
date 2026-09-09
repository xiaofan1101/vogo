// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminUserDataScope is the golang structure for table admin_user_data_scope.
type AdminUserDataScope struct {
	Id            int64       `json:"id"              orm:"id"              description:""`                                           //
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`                                           //
	UserId        int64       `json:"user_id"         orm:"user_id"         description:""`                                           //
	DeptId        int64       `json:"dept_id"         orm:"dept_id"         description:""`                                           //
	CreatedBy     int64       `json:"created_by"      orm:"created_by"      description:""`                                           //
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`                                           //
	DeletedBy     int64       `json:"deleted_by"      orm:"deleted_by"      description:"执行删除的后台用户 ID"`                               // 执行删除的后台用户 ID
	DeletedAt     *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:"软删除时间；NULL 表示有效关联"`                          // 软删除时间；NULL 表示有效关联
	DeleteBatchId int64       `json:"delete_batch_id" orm:"delete_batch_id" description:"当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑"` // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}
