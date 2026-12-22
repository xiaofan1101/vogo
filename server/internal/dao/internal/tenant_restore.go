// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantRestoreDao is the data access object for the table tenant_restore.
type TenantRestoreDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  TenantRestoreColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// TenantRestoreColumns defines and stores column names for the table tenant_restore.
type TenantRestoreColumns struct {
	Id            string //
	TenantId      string //
	BackupId      string // 用的备份（tenant_backup_record.id，manual 或 archive）
	Status        string // 状态: queued/running/success/failed
	Attempts      string // 已领取执行次数，最多 3 次
	LeaseToken    string // 当前执行租约标识，写回事务提交前核对，租约被别的执行者接手时这次写回回滚
	LeaseUntil    string // 当前执行租约到期时间，执行期间每 15 秒续约
	NextAttemptAt string // 下一次可领取时间
	Error         string // 失败或等待重试的原因编码，按查看人的语言显示
	TextParams    string // error 的参数
	RenamedAdmins string // 恢复后账号名撞上、换了名字的管理员：[{id, from, to}]
	CreatedBy     string //
	CreatedByName string // 发起人的账号名，写恢复完成的操作日志用
	CreatedAt     string //
	StartedAt     string //
	FinishedAt    string //
	UpdatedAt     string //
}

// tenantRestoreColumns holds the columns for the table tenant_restore.
var tenantRestoreColumns = TenantRestoreColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	BackupId:      "backup_id",
	Status:        "status",
	Attempts:      "attempts",
	LeaseToken:    "lease_token",
	LeaseUntil:    "lease_until",
	NextAttemptAt: "next_attempt_at",
	Error:         "error",
	TextParams:    "text_params",
	RenamedAdmins: "renamed_admins",
	CreatedBy:     "created_by",
	CreatedByName: "created_by_name",
	CreatedAt:     "created_at",
	StartedAt:     "started_at",
	FinishedAt:    "finished_at",
	UpdatedAt:     "updated_at",
}

// NewTenantRestoreDao creates and returns a new DAO object for table data access.
func NewTenantRestoreDao(handlers ...gdb.ModelHandler) *TenantRestoreDao {
	return &TenantRestoreDao{
		group:    "default",
		table:    "tenant_restore",
		columns:  tenantRestoreColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantRestoreDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantRestoreDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantRestoreDao) Columns() TenantRestoreColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantRestoreDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantRestoreDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantRestoreDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
