// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberRestore is the golang structure for table tenant_member_restore.
type TenantMemberRestore struct {
	Id             string      `json:"id"               orm:"id"               description:""`
	TenantId       string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	BackupId       string      `json:"backup_id"        orm:"backup_id"        description:"用的备份（tenant_backup_record.id，manual 或 archive）"`
	Scope          string      `json:"scope"            orm:"scope"            description:"范围: members 指定会员（member_ids）/changed 备份里有、资料和现在不同的全部会员"`
	MemberIds      *gjson.Json `json:"member_ids"       orm:"member_ids"       description:"指定的会员编号（字符串数组，最多 1000 个）；scope=changed 时为空数组"`
	Status         string      `json:"status"           orm:"status"           description:"状态: queued/running/success/failed"`
	Attempts       int         `json:"attempts"         orm:"attempts"         description:"已领取执行次数，最多 3 次"`
	LeaseToken     string      `json:"lease_token"      orm:"lease_token"      description:"当前执行租约标识，每一批写回前核对，防止过期执行者继续改会员"`
	LeaseUntil     *gtime.Time `json:"lease_until"      orm:"lease_until"      description:"当前执行租约到期时间"`
	NextAttemptAt  *gtime.Time `json:"next_attempt_at"  orm:"next_attempt_at"  description:"下一次可领取时间"`
	CursorMemberId int64       `json:"cursor_member_id" orm:"cursor_member_id" description:"已处理完的最后一个会员编号：每批和这批的改动在同一事务里推进，重试从这里接着做，不会重复改"`
	TotalCount     int         `json:"total_count"      orm:"total_count"      description:"要处理的会员数（指定的会员数，或备份里的会员数）"`
	ProcessedCount int         `json:"processed_count"  orm:"processed_count"  description:"已处理的会员数"`
	RestoredCount  int         `json:"restored_count"   orm:"restored_count"   description:"至少改回了一列资料的会员数"`
	SkippedCount   int         `json:"skipped_count"    orm:"skipped_count"    description:"跳过的项数：整个会员跳过算一项，会员的一列跳过算一项"`
	Skips          *gjson.Json `json:"skips"            orm:"skips"            description:"跳过明细（会员编号、列、原因编码），按处理顺序最多保留前 1000 条"`
	Error          string      `json:"error"            orm:"error"            description:"任务失败的原因编码，按查看人的语言显示"`
	CreatedBy      int64       `json:"created_by"       orm:"created_by"       description:""`
	CreatedByName  string      `json:"created_by_name"  orm:"created_by_name"  description:"发起人的账号名，写会员改动的操作日志用"`
	CreatedAt      *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	StartedAt      *gtime.Time `json:"started_at"       orm:"started_at"       description:""`
	FinishedAt     *gtime.Time `json:"finished_at"      orm:"finished_at"      description:""`
	UpdatedAt      *gtime.Time `json:"updated_at"       orm:"updated_at"       description:""`
}
