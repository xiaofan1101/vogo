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
	Id                  string //
	TenantId            string //
	Name                string //
	TokenKey            string //
	SecretHash          string // 高熵随机 Token 的 SHA-256 摘要，禁止向接口返回
	RoleId              string // 同租户可撤销权限引用；角色失效或失联立即拒绝调用
	Status              string //
	ExpiresAt           string //
	LastUsedAt          string //
	ConfigAppId         string // 同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问
	ConfigEnvironmentId string // 同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问
	NamespaceScopes     string // 配置命名空间访问策略白名单；公开模式必须显式列出名称，不允许通配
	JobId               string // 同租户任务权限引用；0 表示未配置，失效或失联拒绝执行
	Remark              string //
	CreatedBy           string // 操作人弱引用；允许系统值 0 或人员删除后失联
	UpdatedBy           string // 最后操作人弱引用；允许系统值 0 或人员删除后失联
	CreatedAt           string //
	UpdatedAt           string //
}

// openApiTokenColumns holds the columns for the table open_api_token.
var openApiTokenColumns = OpenApiTokenColumns{
	Id:                  "id",
	TenantId:            "tenant_id",
	Name:                "name",
	TokenKey:            "token_key",
	SecretHash:          "secret_hash",
	RoleId:              "role_id",
	Status:              "status",
	ExpiresAt:           "expires_at",
	LastUsedAt:          "last_used_at",
	ConfigAppId:         "config_app_id",
	ConfigEnvironmentId: "config_environment_id",
	NamespaceScopes:     "namespace_scopes",
	JobId:               "job_id",
	Remark:              "remark",
	CreatedBy:           "created_by",
	UpdatedBy:           "updated_by",
	CreatedAt:           "created_at",
	UpdatedAt:           "updated_at",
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
