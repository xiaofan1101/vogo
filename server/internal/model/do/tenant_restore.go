// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantRestore is the golang structure of table tenant_restore for DAO operations like Where/Data.
type TenantRestore struct {
	g.Meta        `orm:"table:tenant_restore, do:true"`
	Id            any         //
	TenantId      any         //
	BackupId      any         // 用的备份（tenant_backup_record.id，manual 或 archive）
	Status        any         // 状态: queued/running/success/failed
	Attempts      any         // 已领取执行次数，最多 3 次
	LeaseToken    any         // 当前执行租约标识，写回事务提交前核对，租约被别的执行者接手时这次写回回滚
	LeaseUntil    *gtime.Time // 当前执行租约到期时间，执行期间每 15 秒续约
	NextAttemptAt *gtime.Time // 下一次可领取时间
	Error         any         // 失败或等待重试的原因编码，按查看人的语言显示
	TextParams    *gjson.Json // error 的参数
	RenamedAdmins *gjson.Json // 恢复后账号名撞上、换了名字的管理员：[{id, from, to}]
	CreatedBy     any         //
	CreatedByName any         // 发起人的账号名，写恢复完成的操作日志用
	CreatedAt     *gtime.Time //
	StartedAt     *gtime.Time //
	FinishedAt    *gtime.Time //
	UpdatedAt     *gtime.Time //
}
