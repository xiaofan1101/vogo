// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OpenApiRegistrationDao is the data access object for the table open_api_registration.
type OpenApiRegistrationDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  OpenApiRegistrationColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// OpenApiRegistrationColumns defines and stores column names for the table open_api_registration.
type OpenApiRegistrationColumns struct {
	Id                  string //
	TenantId            string //
	Code                string //
	Name                string //
	NameEn              string //
	Status              string //
	AuthMode            string //
	PublicKey           string // 公开地址选择器，不是凭证；仅公开并启用时允许使用
	ConfigAppId         string // 同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问
	ConfigEnvironmentId string // 同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问
	NamespaceScopes     string // 配置命名空间访问策略白名单；公开模式必须显式列出名称，不允许通配
	JobId               string // 同租户任务权限引用；0 表示未配置，失效或失联拒绝执行
	DeveloperVisible    string // 开发者可申请：出现在开发者门户的文档和申请清单里
	Remark              string //
	CreatedBy           string // 操作人弱引用；允许系统值 0 或人员删除后失联
	UpdatedBy           string // 最后操作人弱引用；允许系统值 0 或人员删除后失联
	CreatedAt           string //
	UpdatedAt           string //
}

// openApiRegistrationColumns holds the columns for the table open_api_registration.
var openApiRegistrationColumns = OpenApiRegistrationColumns{
	Id:                  "id",
	TenantId:            "tenant_id",
	Code:                "code",
	Name:                "name",
	NameEn:              "name_en",
	Status:              "status",
	AuthMode:            "auth_mode",
	PublicKey:           "public_key",
	ConfigAppId:         "config_app_id",
	ConfigEnvironmentId: "config_environment_id",
	NamespaceScopes:     "namespace_scopes",
	JobId:               "job_id",
	DeveloperVisible:    "developer_visible",
	Remark:              "remark",
	CreatedBy:           "created_by",
	UpdatedBy:           "updated_by",
	CreatedAt:           "created_at",
	UpdatedAt:           "updated_at",
}

// NewOpenApiRegistrationDao creates and returns a new DAO object for table data access.
func NewOpenApiRegistrationDao(handlers ...gdb.ModelHandler) *OpenApiRegistrationDao {
	return &OpenApiRegistrationDao{
		group:    "default",
		table:    "open_api_registration",
		columns:  openApiRegistrationColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OpenApiRegistrationDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OpenApiRegistrationDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OpenApiRegistrationDao) Columns() OpenApiRegistrationColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OpenApiRegistrationDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OpenApiRegistrationDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OpenApiRegistrationDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
