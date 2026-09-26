// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantBackupRecord is the golang structure of table tenant_backup_record for DAO operations like Where/Data.
type TenantBackupRecord struct {
	g.Meta        `orm:"table:tenant_backup_record, do:true"`
	Id            any         //
	TenantId      any         //
	Type          any         //
	Status        any         // 状态: queued/running/success/failed
	Path          any         //
	Size          any         //
	Error         any         //
	Remark        any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	Driver        any         // 备份文件存储驱动: local/s3/minio/oss
	ObjectKey     any         // 对象存储 Key，本地存储时为本地路径
	Url           any         // 对象存储公开访问地址，可为空
	Attempts      any         // 已领取执行次数，恢复重试也计入
	LeaseToken    any         // 当前执行租约标识，防止过期执行者覆盖结果
	LeaseUntil    *gtime.Time // 当前执行租约到期时间
	NextAttemptAt *gtime.Time // 下一次可领取时间
	StartedAt     *gtime.Time // 最近一次执行开始时间
	FinishedAt    *gtime.Time // 最终完成时间
}
