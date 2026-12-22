// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// GenCodesDao is the data access object for the table gen_codes.
type GenCodesDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  GenCodesColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// GenCodesColumns defines and stores column names for the table gen_codes.
type GenCodesColumns struct {
	Id            string //
	TenantId      string //
	GenType       string // 生成类型: 10=增删改查列表 11=关系树列表
	GenTemplate   string // 生成模板: 0=default
	VarName       string // 实体命名(PascalCase)
	Options       string // 配置选项JSON
	DbName        string // 数据库配置名称
	TableName     string // 数据库表名
	TableComment  string // 表注释
	ModuleName    string // 模块名称
	BusinessName  string // 业务名称
	SchemaName    string // Schema名称
	MasterColumns string // 主表字段配置JSON数组
	GenStatus     string // 生成状态: 0=未生成 1=已生成
	MenuId        string // 本配置生成并登记的页面菜单 ID，0 表示尚未生成；再次生成只更新这个菜单及其按钮
	Remark        string //
	CreatedBy     string //
	UpdatedBy     string //
	DeletedBy     string //
	CreatedAt     string //
	UpdatedAt     string //
	DeletedAt     string //
}

// genCodesColumns holds the columns for the table gen_codes.
var genCodesColumns = GenCodesColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	GenType:       "gen_type",
	GenTemplate:   "gen_template",
	VarName:       "var_name",
	Options:       "options",
	DbName:        "db_name",
	TableName:     "table_name",
	TableComment:  "table_comment",
	ModuleName:    "module_name",
	BusinessName:  "business_name",
	SchemaName:    "schema_name",
	MasterColumns: "master_columns",
	GenStatus:     "gen_status",
	MenuId:        "menu_id",
	Remark:        "remark",
	CreatedBy:     "created_by",
	UpdatedBy:     "updated_by",
	DeletedBy:     "deleted_by",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
	DeletedAt:     "deleted_at",
}

// NewGenCodesDao creates and returns a new DAO object for table data access.
func NewGenCodesDao(handlers ...gdb.ModelHandler) *GenCodesDao {
	return &GenCodesDao{
		group:    "default",
		table:    "gen_codes",
		columns:  genCodesColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *GenCodesDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *GenCodesDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *GenCodesDao) Columns() GenCodesColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *GenCodesDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *GenCodesDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *GenCodesDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
