// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// MonitorAlertDeliveryDao is the data access object for the table monitor_alert_delivery.
type MonitorAlertDeliveryDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  MonitorAlertDeliveryColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// MonitorAlertDeliveryColumns defines and stores column names for the table monitor_alert_delivery.
type MonitorAlertDeliveryColumns struct {
	Id                 string //
	TenantId           string //
	IncidentId         string //
	Channel            string //
	ReceiverCiphertext string //
	ReceiverMasked     string //
	Status             string //
	RetryCount         string //
	Retryable          string // 失败后还会不会自动重试：再发也一样会失败的（如接收方要求跳转）为 false，人工重试时恢复为 true
	ScheduledAt        string //
	SentAt             string //
	Error              string //
	TextParams         string // error 的参数：系统写的原因和失败原因存翻译编码，读出时按查看人的语言渲染
	CreatedAt          string //
	UpdatedAt          string //
	Kind               string // 通知内容：firing 告警，resolved 恢复
}

// monitorAlertDeliveryColumns holds the columns for the table monitor_alert_delivery.
var monitorAlertDeliveryColumns = MonitorAlertDeliveryColumns{
	Id:                 "id",
	TenantId:           "tenant_id",
	IncidentId:         "incident_id",
	Channel:            "channel",
	ReceiverCiphertext: "receiver_ciphertext",
	ReceiverMasked:     "receiver_masked",
	Status:             "status",
	RetryCount:         "retry_count",
	Retryable:          "retryable",
	ScheduledAt:        "scheduled_at",
	SentAt:             "sent_at",
	Error:              "error",
	TextParams:         "text_params",
	CreatedAt:          "created_at",
	UpdatedAt:          "updated_at",
	Kind:               "kind",
}

// NewMonitorAlertDeliveryDao creates and returns a new DAO object for table data access.
func NewMonitorAlertDeliveryDao(handlers ...gdb.ModelHandler) *MonitorAlertDeliveryDao {
	return &MonitorAlertDeliveryDao{
		group:    "default",
		table:    "monitor_alert_delivery",
		columns:  monitorAlertDeliveryColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *MonitorAlertDeliveryDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *MonitorAlertDeliveryDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *MonitorAlertDeliveryDao) Columns() MonitorAlertDeliveryColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *MonitorAlertDeliveryDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *MonitorAlertDeliveryDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *MonitorAlertDeliveryDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
