// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminIdentitySourceDao is the data access object for the table admin_identity_source.
type AdminIdentitySourceDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  AdminIdentitySourceColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// AdminIdentitySourceColumns defines and stores column names for the table admin_identity_source.
type AdminIdentitySourceColumns struct {
	Id               string //
	TenantId         string // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	Name             string // 显示名称
	Kind             string // 身份源类型：目录适配器、仅人事同步 moka/beisen 或仅登录 oauth2/oidc/saml
	Status           string // 业务状态，不等同本地后台账号启停状态
	Version          string // 乐观配置版本；修改后旧身份验证失效
	Settings         string // 使用租户、来源 ID 与用途绑定的加密配置；禁止明文存储服务凭证
	AutoCreate       string // 登录身份源允许准入且匹配角色后建号；人事数据源禁止建号
	SyncInterval     string // 全量同步间隔秒数；登录身份源不大于状态有效期一半，人事数据源按配置执行
	StaleSeconds     string // 目录身份验证结果最大有效秒数
	MaxRevokePercent string // 自动同步允许的撤销比例，超过阈值需人工核对
	RootDeptId       string // 来源独立根部门；0 表示尚未同步生成
	NextSyncAt       string // 下一次目录检查时间
	LastSyncAt       string // 最近成功应用完整快照的时间
	LastError        string // 脱敏后的最近同步错误
	CreatedBy        string // 同租户后台创建人；历史审计引用
	UpdatedBy        string // 同租户后台最后修改人；历史审计引用
	CreatedAt        string // 创建时间
	UpdatedAt        string // 更新时间
}

// adminIdentitySourceColumns holds the columns for the table admin_identity_source.
var adminIdentitySourceColumns = AdminIdentitySourceColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	Name:             "name",
	Kind:             "kind",
	Status:           "status",
	Version:          "version",
	Settings:         "settings",
	AutoCreate:       "auto_create",
	SyncInterval:     "sync_interval",
	StaleSeconds:     "stale_seconds",
	MaxRevokePercent: "max_revoke_percent",
	RootDeptId:       "root_dept_id",
	NextSyncAt:       "next_sync_at",
	LastSyncAt:       "last_sync_at",
	LastError:        "last_error",
	CreatedBy:        "created_by",
	UpdatedBy:        "updated_by",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
}

// NewAdminIdentitySourceDao creates and returns a new DAO object for table data access.
func NewAdminIdentitySourceDao(handlers ...gdb.ModelHandler) *AdminIdentitySourceDao {
	return &AdminIdentitySourceDao{
		group:    "default",
		table:    "admin_identity_source",
		columns:  adminIdentitySourceColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminIdentitySourceDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminIdentitySourceDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminIdentitySourceDao) Columns() AdminIdentitySourceColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminIdentitySourceDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminIdentitySourceDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminIdentitySourceDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
