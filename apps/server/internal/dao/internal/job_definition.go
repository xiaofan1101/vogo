// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// JobDefinitionDao is the data access object for the table job_definition.
type JobDefinitionDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  JobDefinitionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// JobDefinitionColumns defines and stores column names for the table job_definition.
type JobDefinitionColumns struct {
	Id                   string //
	TenantId             string //
	RuntimeEnvironmentId string //
	DeptId               string //
	Code                 string //
	Name                 string //
	Description          string //
	ScheduleType         string //
	CronExpression       string //
	Timezone             string //
	IntervalSeconds      string //
	NextTriggerAt        string //
	MisfirePolicy        string //
	HandlerType          string //
	HandlerParams        string // 不加密的任务配置：Python、Go 任务是脚本名称、参数和加密参数名（secretParams），HTTP 任务是地址、方法、请求头、请求体和加密请求头名（secretHeaders）
	SecretParams         string // 填写人勾选加密的参数值（名称到值），用平台主密钥信封加密，绑定租户和任务编号；执行快照不存
	AgentSelector        string //
	RouteStrategy        string //
	BlockStrategy        string //
	TimeoutSeconds       string //
	RetryCount           string //
	RetryIntervalSeconds string //
	ShardCount           string //
	MaxConcurrency       string //
	ApiTriggerEnabled    string //
	Status               string //
	Version              string //
	LastTriggeredAt      string //
	CreatedBy            string //
	UpdatedBy            string //
	DeletedBy            string //
	CreatedAt            string //
	UpdatedAt            string //
	DeletedAt            string //
	DeleteBatchId        string // 所属主记录删除批次；独立删除为空
	ScheduleIssue        string // 尚未解决的自动调度问题：延期、错过计划、配额不足、不可用或调度失败
	ScheduleIssueAt      string // 未触发的计划时间，成功调度或重设计划时清空
}

// jobDefinitionColumns holds the columns for the table job_definition.
var jobDefinitionColumns = JobDefinitionColumns{
	Id:                   "id",
	TenantId:             "tenant_id",
	RuntimeEnvironmentId: "runtime_environment_id",
	DeptId:               "dept_id",
	Code:                 "code",
	Name:                 "name",
	Description:          "description",
	ScheduleType:         "schedule_type",
	CronExpression:       "cron_expression",
	Timezone:             "timezone",
	IntervalSeconds:      "interval_seconds",
	NextTriggerAt:        "next_trigger_at",
	MisfirePolicy:        "misfire_policy",
	HandlerType:          "handler_type",
	HandlerParams:        "handler_params",
	SecretParams:         "secret_params",
	AgentSelector:        "agent_selector",
	RouteStrategy:        "route_strategy",
	BlockStrategy:        "block_strategy",
	TimeoutSeconds:       "timeout_seconds",
	RetryCount:           "retry_count",
	RetryIntervalSeconds: "retry_interval_seconds",
	ShardCount:           "shard_count",
	MaxConcurrency:       "max_concurrency",
	ApiTriggerEnabled:    "api_trigger_enabled",
	Status:               "status",
	Version:              "version",
	LastTriggeredAt:      "last_triggered_at",
	CreatedBy:            "created_by",
	UpdatedBy:            "updated_by",
	DeletedBy:            "deleted_by",
	CreatedAt:            "created_at",
	UpdatedAt:            "updated_at",
	DeletedAt:            "deleted_at",
	DeleteBatchId:        "delete_batch_id",
	ScheduleIssue:        "schedule_issue",
	ScheduleIssueAt:      "schedule_issue_at",
}

// NewJobDefinitionDao creates and returns a new DAO object for table data access.
func NewJobDefinitionDao(handlers ...gdb.ModelHandler) *JobDefinitionDao {
	return &JobDefinitionDao{
		group:    "default",
		table:    "job_definition",
		columns:  jobDefinitionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *JobDefinitionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *JobDefinitionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *JobDefinitionDao) Columns() JobDefinitionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *JobDefinitionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *JobDefinitionDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *JobDefinitionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
