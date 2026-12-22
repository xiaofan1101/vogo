// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminUserDataScope is the golang structure of table admin_user_data_scope for DAO operations like Where/Data.
type AdminUserDataScope struct {
	g.Meta        `orm:"table:admin_user_data_scope, do:true"`
	Id            any         //
	TenantId      any         //
	UserId        any         //
	DeptId        any         //
	CreatedBy     any         //
	CreatedAt     *gtime.Time //
	DeletedBy     any         // 执行删除的后台用户 ID
	DeletedAt     *gtime.Time // 软删除时间；NULL 表示有效关联
	DeleteBatchId any         // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}
