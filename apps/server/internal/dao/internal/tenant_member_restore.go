// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberRestoreDao is the data access object for the table tenant_member_restore.
type TenantMemberRestoreDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  TenantMemberRestoreColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// TenantMemberRestoreColumns defines and stores column names for the table tenant_member_restore.
type TenantMemberRestoreColumns struct {
	Id             string //
	TenantId       string //
	BackupId       string // 用的备份（tenant_backup_record.id，manual 或 archive）
	Scope          string // 范围: members 指定会员（member_ids）/changed 备份里有、资料和现在不同的全部会员
	MemberIds      string // 指定的会员编号（字符串数组，最多 1000 个）；scope=changed 时为空数组
	Status         string // 状态: queued/running/success/failed
	Attempts       string // 已领取执行次数，最多 3 次
	LeaseToken     string // 当前执行租约标识，每一批写回前核对，防止过期执行者继续改会员
	LeaseUntil     string // 当前执行租约到期时间
	NextAttemptAt  string // 下一次可领取时间
	CursorMemberId string // 已处理完的最后一个会员编号：每批和这批的改动在同一事务里推进，重试从这里接着做，不会重复改
	TotalCount     string // 要处理的会员数（指定的会员数，或备份里的会员数）
	ProcessedCount string // 已处理的会员数
	RestoredCount  string // 至少改回了一列资料的会员数
	SkippedCount   string // 跳过的项数：整个会员跳过算一项，会员的一列跳过算一项
	Skips          string // 跳过明细（会员编号、列、原因编码），按处理顺序最多保留前 1000 条
	Error          string // 任务失败的原因编码，按查看人的语言显示
	CreatedBy      string //
	CreatedByName  string // 发起人的账号名，写会员改动的操作日志用
	CreatedAt      string //
	StartedAt      string //
	FinishedAt     string //
	UpdatedAt      string //
}

// tenantMemberRestoreColumns holds the columns for the table tenant_member_restore.
var tenantMemberRestoreColumns = TenantMemberRestoreColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	BackupId:       "backup_id",
	Scope:          "scope",
	MemberIds:      "member_ids",
	Status:         "status",
	Attempts:       "attempts",
	LeaseToken:     "lease_token",
	LeaseUntil:     "lease_until",
	NextAttemptAt:  "next_attempt_at",
	CursorMemberId: "cursor_member_id",
	TotalCount:     "total_count",
	ProcessedCount: "processed_count",
	RestoredCount:  "restored_count",
	SkippedCount:   "skipped_count",
	Skips:          "skips",
	Error:          "error",
	CreatedBy:      "created_by",
	CreatedByName:  "created_by_name",
	CreatedAt:      "created_at",
	StartedAt:      "started_at",
	FinishedAt:     "finished_at",
	UpdatedAt:      "updated_at",
}

// NewTenantMemberRestoreDao creates and returns a new DAO object for table data access.
func NewTenantMemberRestoreDao(handlers ...gdb.ModelHandler) *TenantMemberRestoreDao {
	return &TenantMemberRestoreDao{
		group:    "default",
		table:    "tenant_member_restore",
		columns:  tenantMemberRestoreColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberRestoreDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberRestoreDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberRestoreDao) Columns() TenantMemberRestoreColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberRestoreDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberRestoreDao) Ctx(ctx context.Context) *gdb.Model {
	model := dao.DB().Model(dao.table)
	for _, handler := range dao.handlers {
		model = handler(model)
	}
	return model.Safe().Ctx(ctx)
}

// Transaction wraps the transaction logic using function f.
// It rolls back the transaction and returns the error if function f returns a non-nil error.
// It commits the transaction and returns nil if function f returns nil.
//
// Note: Do not commit or roll back the transaction in function f,
// as it is automatically handled by this function.
func (dao *TenantMemberRestoreDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
