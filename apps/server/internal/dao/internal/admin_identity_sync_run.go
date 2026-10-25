// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminIdentitySyncRunDao is the data access object for the table admin_identity_sync_run.
type AdminIdentitySyncRunDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  AdminIdentitySyncRunColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// AdminIdentitySyncRunColumns defines and stores column names for the table admin_identity_sync_run.
type AdminIdentitySyncRunColumns struct {
	Id            string //
	TenantId      string // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId      string // 同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除
	SourceVersion string // 本次身份验证或同步绑定的来源配置版本
	Mode          string // preview 手动预览或 scheduled 自动检查
	Status        string // 业务状态，不等同本地后台账号启停状态
	ActorId       string // 发起同步的后台用户；系统调度为 0
	LeaseUntil    string // 运行租约截止；中断读取不可应用
	Snapshot      string // 只用于有期限的同步执行预览的加密目录快照，不包含用户密码
	Summary       string // 同步对象数量和撤销规模汇总
	ErrorMessage  string // 安全的批次失败原因，不含上游密钥或响应正文
	CreatedAt     string // 创建时间
	FinishedAt    string // 读取或应用完成时间
}

// adminIdentitySyncRunColumns holds the columns for the table admin_identity_sync_run.
var adminIdentitySyncRunColumns = AdminIdentitySyncRunColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	SourceId:      "source_id",
	SourceVersion: "source_version",
	Mode:          "mode",
	Status:        "status",
	ActorId:       "actor_id",
	LeaseUntil:    "lease_until",
	Snapshot:      "snapshot",
	Summary:       "summary",
	ErrorMessage:  "error_message",
	CreatedAt:     "created_at",
	FinishedAt:    "finished_at",
}

// NewAdminIdentitySyncRunDao creates and returns a new DAO object for table data access.
func NewAdminIdentitySyncRunDao(handlers ...gdb.ModelHandler) *AdminIdentitySyncRunDao {
	return &AdminIdentitySyncRunDao{
		group:    "default",
		table:    "admin_identity_sync_run",
		columns:  adminIdentitySyncRunColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminIdentitySyncRunDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminIdentitySyncRunDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminIdentitySyncRunDao) Columns() AdminIdentitySyncRunColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminIdentitySyncRunDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminIdentitySyncRunDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminIdentitySyncRunDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
