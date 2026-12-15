// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMaintenance is the golang structure of table tenant_maintenance for DAO operations like Where/Data.
type TenantMaintenance struct {
	g.Meta        `orm:"table:tenant_maintenance, do:true"`
	TenantId      any         //
	Reason        any         // 原因: restore 恢复回原租户/member_restore 从备份恢复会员资料
	TaskId        any         // 对应的任务编号（tenant_restore.id 或 tenant_member_restore.id）
	StartedAt     *gtime.Time // 进入维护的时间
	StartedBy     any         // 发起恢复的平台用户
	StartedByName any         // 发起恢复的平台用户的账号名
}
