// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberRestore is the golang structure of table tenant_member_restore for DAO operations like Where/Data.
type TenantMemberRestore struct {
	g.Meta         `orm:"table:tenant_member_restore, do:true"`
	Id             any         //
	TenantId       any         //
	BackupId       any         // 用的备份（tenant_backup_record.id，manual 或 archive）
	Scope          any         // 范围: members 指定会员（member_ids）/changed 备份里有、资料和现在不同的全部会员
	MemberIds      *gjson.Json // 指定的会员编号（字符串数组，最多 1000 个）；scope=changed 时为空数组
	Status         any         // 状态: queued/running/success/failed
	Attempts       any         // 已领取执行次数，最多 3 次
	LeaseToken     any         // 当前执行租约标识，每一批写回前核对，防止过期执行者继续改会员
	LeaseUntil     *gtime.Time // 当前执行租约到期时间
	NextAttemptAt  *gtime.Time // 下一次可领取时间
	CursorMemberId any         // 已处理完的最后一个会员编号：每批和这批的改动在同一事务里推进，重试从这里接着做，不会重复改
	TotalCount     any         // 要处理的会员数（指定的会员数，或备份里的会员数）
	ProcessedCount any         // 已处理的会员数
	RestoredCount  any         // 至少改回了一列资料的会员数
	SkippedCount   any         // 跳过的项数：整个会员跳过算一项，会员的一列跳过算一项
	Skips          *gjson.Json // 跳过明细（会员编号、列、原因编码），按处理顺序最多保留前 1000 条
	Error          any         // 任务失败的原因编码，按查看人的语言显示
	CreatedBy      any         //
	CreatedByName  any         // 发起人的账号名，写会员改动的操作日志用
	CreatedAt      *gtime.Time //
	StartedAt      *gtime.Time //
	FinishedAt     *gtime.Time //
	UpdatedAt      *gtime.Time //
}
