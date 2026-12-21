// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OpenApiTokenDao is the data access object for the table open_api_token.
type OpenApiTokenDao struct {
	table    string              // table is the underlying table name of the DAO.
	group    string              // group is the database configuration group name of the current DAO.
	columns  OpenApiTokenColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler  // handlers for customized model modification.
}

// OpenApiTokenColumns defines and stores column names for the table open_api_token.
type OpenApiTokenColumns struct {
	Id              string //
	TenantId        string //
	AppId           string // 所属应用，同租户强引用；删除应用时同事务删除
	Name            string //
	TokenKey        string //
	SecretHash      string // 高熵随机 Token 的 SHA-256 摘要，禁止向接口返回
	Status          string //
	ExpiresAt       string //
	LastUsedAt      string //
	ExpiryReminded  string // 已发的到期提醒档位：0 未提醒，30、7 为到期前天数
	Remark          string //
	CreatedBy       string // 操作人弱引用；允许系统值 0 或人员删除后失联
	CreatedByMember string // 开发者签发时的会员 ID，弱引用；管理员签发时为 0
	UpdatedBy       string // 最后操作人弱引用；允许系统值 0 或人员删除后失联
	CreatedAt       string //
	UpdatedAt       string //
}

// openApiTokenColumns holds the columns for the table open_api_token.
var openApiTokenColumns = OpenApiTokenColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	AppId:           "app_id",
	Name:            "name",
	TokenKey:        "token_key",
	SecretHash:      "secret_hash",
	Status:          "status",
	ExpiresAt:       "expires_at",
	LastUsedAt:      "last_used_at",
	ExpiryReminded:  "expiry_reminded",
	Remark:          "remark",
	CreatedBy:       "created_by",
	CreatedByMember: "created_by_member",
	UpdatedBy:       "updated_by",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
}

// NewOpenApiTokenDao creates and returns a new DAO object for table data access.
func NewOpenApiTokenDao(handlers ...gdb.ModelHandler) *OpenApiTokenDao {
	return &OpenApiTokenDao{
		group:    "default",
		table:    "open_api_token",
		columns:  openApiTokenColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OpenApiTokenDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OpenApiTokenDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OpenApiTokenDao) Columns() OpenApiTokenColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OpenApiTokenDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OpenApiTokenDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OpenApiTokenDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
