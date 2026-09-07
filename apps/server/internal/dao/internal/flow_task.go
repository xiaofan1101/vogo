// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// FlowTaskDao is the data access object for the table flow_task.
type FlowTaskDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  FlowTaskColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// FlowTaskColumns defines and stores column names for the table flow_task.
type FlowTaskColumns struct {
	Id             string //
	TenantId       string //
	InstanceId     string // 同租户强关系，写入时验证，随父记录清理
	StepIndex      string //
	StepName       string //
	Round          string //
	AssigneeId     string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	AssigneeName   string //
	OriginalUserId string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	Kind           string //
	Status         string //
	DueAt          string //
	RemindedAt     string //
	CreatedAt      string //
	CompletedAt    string //
}

// flowTaskColumns holds the columns for the table flow_task.
var flowTaskColumns = FlowTaskColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	InstanceId:     "instance_id",
	StepIndex:      "step_index",
	StepName:       "step_name",
	Round:          "round",
	AssigneeId:     "assignee_id",
	AssigneeName:   "assignee_name",
	OriginalUserId: "original_user_id",
	Kind:           "kind",
	Status:         "status",
	DueAt:          "due_at",
	RemindedAt:     "reminded_at",
	CreatedAt:      "created_at",
	CompletedAt:    "completed_at",
}

// NewFlowTaskDao creates and returns a new DAO object for table data access.
func NewFlowTaskDao(handlers ...gdb.ModelHandler) *FlowTaskDao {
	return &FlowTaskDao{
		group:    "default",
		table:    "flow_task",
		columns:  flowTaskColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *FlowTaskDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *FlowTaskDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *FlowTaskDao) Columns() FlowTaskColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *FlowTaskDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *FlowTaskDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *FlowTaskDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
