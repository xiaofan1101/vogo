// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminIdentityTicketDao is the data access object for the table admin_identity_ticket.
type AdminIdentityTicketDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  AdminIdentityTicketColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// AdminIdentityTicketColumns defines and stores column names for the table admin_identity_ticket.
type AdminIdentityTicketColumns struct {
	Id            string //
	TenantId      string // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId      string // 同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除
	SourceVersion string // 本次身份验证或同步绑定的来源配置版本
	StateHash     string // OAuth/OIDC state 或 SAML RelayState 的 SHA-256 摘要
	BrowserHash   string // HttpOnly 浏览器 nonce 的 SHA-256 摘要
	Payload       string // SAML 已验证身份的加密临时快照；租户和票据 ID 绑定，OAuth/OIDC 留空，随票据消费或过期删除
	ExpiresAt     string // 浏览器登录请求截止时间，五分钟后失效
	CreatedAt     string // 创建时间
}

// adminIdentityTicketColumns holds the columns for the table admin_identity_ticket.
var adminIdentityTicketColumns = AdminIdentityTicketColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	SourceId:      "source_id",
	SourceVersion: "source_version",
	StateHash:     "state_hash",
	BrowserHash:   "browser_hash",
	Payload:       "payload",
	ExpiresAt:     "expires_at",
	CreatedAt:     "created_at",
}

// NewAdminIdentityTicketDao creates and returns a new DAO object for table data access.
func NewAdminIdentityTicketDao(handlers ...gdb.ModelHandler) *AdminIdentityTicketDao {
	return &AdminIdentityTicketDao{
		group:    "default",
		table:    "admin_identity_ticket",
		columns:  adminIdentityTicketColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminIdentityTicketDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminIdentityTicketDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminIdentityTicketDao) Columns() AdminIdentityTicketColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminIdentityTicketDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminIdentityTicketDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminIdentityTicketDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
