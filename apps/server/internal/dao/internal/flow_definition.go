// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// FlowDefinitionDao is the data access object for the table flow_definition.
type FlowDefinitionDao struct {
	table    string                // table is the underlying table name of the DAO.
	group    string                // group is the database configuration group name of the current DAO.
	columns  FlowDefinitionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler    // handlers for customized model modification.
}

// FlowDefinitionColumns defines and stores column names for the table flow_definition.
type FlowDefinitionColumns struct {
	Id                 string //
	TenantId           string //
	Code               string //
	Name               string //
	Category           string //
	Description        string //
	Enabled            string //
	Draft              string // 结构可变的表单字段及审批节点配置，发布时严格校验
	Revision           string //
	PublishedVersionId string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	CreatedBy          string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	UpdatedBy          string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	CreatedAt          string //
	UpdatedAt          string //
}

// flowDefinitionColumns holds the columns for the table flow_definition.
var flowDefinitionColumns = FlowDefinitionColumns{
	Id:                 "id",
	TenantId:           "tenant_id",
	Code:               "code",
	Name:               "name",
	Category:           "category",
	Description:        "description",
	Enabled:            "enabled",
	Draft:              "draft",
	Revision:           "revision",
	PublishedVersionId: "published_version_id",
	CreatedBy:          "created_by",
	UpdatedBy:          "updated_by",
	CreatedAt:          "created_at",
	UpdatedAt:          "updated_at",
}

// NewFlowDefinitionDao creates and returns a new DAO object for table data access.
func NewFlowDefinitionDao(handlers ...gdb.ModelHandler) *FlowDefinitionDao {
	return &FlowDefinitionDao{
		group:    "default",
		table:    "flow_definition",
		columns:  flowDefinitionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *FlowDefinitionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *FlowDefinitionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *FlowDefinitionDao) Columns() FlowDefinitionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *FlowDefinitionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *FlowDefinitionDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *FlowDefinitionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
