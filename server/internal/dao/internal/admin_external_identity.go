// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminExternalIdentityDao is the data access object for the table admin_external_identity.
type AdminExternalIdentityDao struct {
	table    string                       // table is the underlying table name of the DAO.
	group    string                       // group is the database configuration group name of the current DAO.
	columns  AdminExternalIdentityColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler           // handlers for customized model modification.
}

// AdminExternalIdentityColumns defines and stores column names for the table admin_external_identity.
type AdminExternalIdentityColumns struct {
	Id               string //
	TenantId         string // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId         string // 同租户 admin_identity_source.id；身份源仅停用不硬删除
	EmployeeId       string // 目录身份创建时关联的员工 ID；纯登录身份为 0
	EmploymentStatus string // 目录员工状态，与后台登录准入状态分开
	ExternalId       string // 来源内稳定身份标识，覆盖撤销记录的唯一性阻止已删除用户被同步重建
	UserId           string // 有效绑定为同租户强关系；撤销后允许账号硬删除并置空，禁止同步自动重新准入
	Username         string // 目录登录名称快照；不是绑定标识
	DisplayName      string // 目录姓名快照
	Status           string // 业务状态，不等同本地后台账号启停状态
	VerifiedAt       string // 最近成功确认准入的时间
	ValidUntil       string // 目录身份状态验证结果截止时间
	SourceVersion    string // 本次身份验证或同步绑定的来源配置版本
	Snapshot         string // 同步预览密文或最小身份资料；不存储用户密码
	Reason           string // 脱敏后的冲突或状态原因
	DeleteBatchId    string // 可选本地删除审计批次；不用于自动恢复身份
	CreatedAt        string // 创建时间
	UpdatedAt        string // 更新时间
}

// adminExternalIdentityColumns holds the columns for the table admin_external_identity.
var adminExternalIdentityColumns = AdminExternalIdentityColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	SourceId:         "source_id",
	EmployeeId:       "employee_id",
	EmploymentStatus: "employment_status",
	ExternalId:       "external_id",
	UserId:           "user_id",
	Username:         "username",
	DisplayName:      "display_name",
	Status:           "status",
	VerifiedAt:       "verified_at",
	ValidUntil:       "valid_until",
	SourceVersion:    "source_version",
	Snapshot:         "snapshot",
	Reason:           "reason",
	DeleteBatchId:    "delete_batch_id",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
}

// NewAdminExternalIdentityDao creates and returns a new DAO object for table data access.
func NewAdminExternalIdentityDao(handlers ...gdb.ModelHandler) *AdminExternalIdentityDao {
	return &AdminExternalIdentityDao{
		group:    "default",
		table:    "admin_external_identity",
		columns:  adminExternalIdentityColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminExternalIdentityDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminExternalIdentityDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminExternalIdentityDao) Columns() AdminExternalIdentityColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminExternalIdentityDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminExternalIdentityDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminExternalIdentityDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
