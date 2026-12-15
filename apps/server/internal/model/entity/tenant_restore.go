// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantRestore is the golang structure for table tenant_restore.
type TenantRestore struct {
	Id            string      `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	BackupId      string      `json:"backup_id"       orm:"backup_id"       description:"用的备份（tenant_backup_record.id，manual 或 archive）"`
	Status        string      `json:"status"          orm:"status"          description:"状态: queued/running/success/failed"`
	Attempts      int         `json:"attempts"        orm:"attempts"        description:"已领取执行次数，最多 3 次"`
	LeaseToken    string      `json:"lease_token"     orm:"lease_token"     description:"当前执行租约标识，写回事务提交前核对，租约被别的执行者接手时这次写回回滚"`
	LeaseUntil    *gtime.Time `json:"lease_until"     orm:"lease_until"     description:"当前执行租约到期时间，执行期间每 15 秒续约"`
	NextAttemptAt *gtime.Time `json:"next_attempt_at" orm:"next_attempt_at" description:"下一次可领取时间"`
	Error         string      `json:"error"           orm:"error"           description:"失败或等待重试的原因编码，按查看人的语言显示"`
	TextParams    *gjson.Json `json:"text_params"     orm:"text_params"     description:"error 的参数"`
	RenamedAdmins *gjson.Json `json:"renamed_admins"  orm:"renamed_admins"  description:"恢复后账号名撞上、换了名字的管理员：[{id, from, to}]"`
	CreatedBy     int64       `json:"created_by"      orm:"created_by"      description:""`
	CreatedByName string      `json:"created_by_name" orm:"created_by_name" description:"发起人的账号名，写恢复完成的操作日志用"`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	StartedAt     *gtime.Time `json:"started_at"      orm:"started_at"      description:""`
	FinishedAt    *gtime.Time `json:"finished_at"     orm:"finished_at"     description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
}
