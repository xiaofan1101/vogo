// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// FlowEventDao is the data access object for the table flow_event.
type FlowEventDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  FlowEventColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// FlowEventColumns defines and stores column names for the table flow_event.
type FlowEventColumns struct {
	Id          string //
	TenantId    string //
	InstanceId  string // 同租户强关系，写入时验证，随父记录清理
	TaskId      string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	ActorId     string // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	ActorName   string //
	Action      string //
	Comment     string //
	TextParams  string // comment 的参数：系统写的意见（流程阻塞原因等）存翻译编码，读出时按查看人的语言渲染；审批人填写的意见不用这一列
	RequestKey  string //
	RequestHash string //
	CreatedAt   string //
}

// flowEventColumns holds the columns for the table flow_event.
var flowEventColumns = FlowEventColumns{
	Id:          "id",
	TenantId:    "tenant_id",
	InstanceId:  "instance_id",
	TaskId:      "task_id",
	ActorId:     "actor_id",
	ActorName:   "actor_name",
	Action:      "action",
	Comment:     "comment",
	TextParams:  "text_params",
	RequestKey:  "request_key",
	RequestHash: "request_hash",
	CreatedAt:   "created_at",
}

// NewFlowEventDao creates and returns a new DAO object for table data access.
func NewFlowEventDao(handlers ...gdb.ModelHandler) *FlowEventDao {
	return &FlowEventDao{
		group:    "default",
		table:    "flow_event",
		columns:  flowEventColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *FlowEventDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *FlowEventDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *FlowEventDao) Columns() FlowEventColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *FlowEventDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *FlowEventDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *FlowEventDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
