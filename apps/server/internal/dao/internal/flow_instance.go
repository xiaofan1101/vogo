// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// FlowInstanceDao is the data access object for the table flow_instance.
type FlowInstanceDao struct {
	table    string              // table is the underlying table name of the DAO.
	group    string              // group is the database configuration group name of the current DAO.
	columns  FlowInstanceColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler  // handlers for customized model modification.
}

// FlowInstanceColumns defines and stores column names for the table flow_instance.
type FlowInstanceColumns struct {
	Id             string //
	TenantId       string //
	DefinitionId   string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	VersionId      string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	Version        string //
	FlowName       string //
	Number         string //
	Title          string //
	InitiatorId    string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	InitiatorName  string //
	DeptId         string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	BusinessKey    string //
	RequestKey     string //
	RequestHash    string //
	Priority       string //
	Status         string //
	StepIndex      string //
	Round          string //
	Revision       string //
	FormData       string //
	ConfigSnapshot string // 不可变流程版本快照，历史查询不依赖配置对象
	CreatedAt      string //
	UpdatedAt      string //
	EndedAt        string // 终态默认保留180天，按租户每批最多100条联动清理任务和事件
}

// flowInstanceColumns holds the columns for the table flow_instance.
var flowInstanceColumns = FlowInstanceColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	DefinitionId:   "definition_id",
	VersionId:      "version_id",
	Version:        "version",
	FlowName:       "flow_name",
	Number:         "number",
	Title:          "title",
	InitiatorId:    "initiator_id",
	InitiatorName:  "initiator_name",
	DeptId:         "dept_id",
	BusinessKey:    "business_key",
	RequestKey:     "request_key",
	RequestHash:    "request_hash",
	Priority:       "priority",
	Status:         "status",
	StepIndex:      "step_index",
	Round:          "round",
	Revision:       "revision",
	FormData:       "form_data",
	ConfigSnapshot: "config_snapshot",
	CreatedAt:      "created_at",
	UpdatedAt:      "updated_at",
	EndedAt:        "ended_at",
}

// NewFlowInstanceDao creates and returns a new DAO object for table data access.
func NewFlowInstanceDao(handlers ...gdb.ModelHandler) *FlowInstanceDao {
	return &FlowInstanceDao{
		group:    "default",
		table:    "flow_instance",
		columns:  flowInstanceColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *FlowInstanceDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *FlowInstanceDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *FlowInstanceDao) Columns() FlowInstanceColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *FlowInstanceDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *FlowInstanceDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *FlowInstanceDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
