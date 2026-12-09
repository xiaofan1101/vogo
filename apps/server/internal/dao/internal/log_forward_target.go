// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// LogForwardTargetDao is the data access object for the table log_forward_target.
type LogForwardTargetDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  LogForwardTargetColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// LogForwardTargetColumns defines and stores column names for the table log_forward_target.
type LogForwardTargetColumns struct {
	Id               string //
	TenantId         string //
	Name             string //
	Kind             string // 目标类型：kafka、elasticsearch（含 OpenSearch）、splunk（HEC）、http（NDJSON）
	Enabled          string //
	LogTypes         string // 外发的日志种类：operation、admin_login、member_login、cron、sms、job、runtime（运行日志只限平台目标）
	TenantScope      string // 租户范围：own 本租户（租户目标）；platform 只发平台租户；all 全部租户；include 只发指定租户；exclude 全部租户但排除指定租户
	ScopeTenantIds   string // include、exclude 时的租户编号列表
	IncludeBodies    string // 是否带请求参数、响应和变更前后
	Settings         string // 连接设置（不含密钥）：地址、topic、索引、认证方式等
	SecretCiphertext string // 密码、令牌、API Key 的密文，用平台加密主密钥信封加密，绑定租户和目标编号
	Revision         string // 外发设置版本：日志种类、租户范围、类型、名称、启停变化时加 1，用于给租户管理员发通知
	EffectiveFrom    string // 从这个时间之后的日志开始外发；启用、重新发送时更新
	LastSuccessAt    string //
	LastError        string // 最近一次发送失败的原因（翻译编码），与 last_error_params 一起按查看人语言显示
	LastErrorParams  string //
	LastErrorAt      string //
	CreatedBy        string //
	UpdatedBy        string //
	CreatedAt        string //
	UpdatedAt        string //
}

// logForwardTargetColumns holds the columns for the table log_forward_target.
var logForwardTargetColumns = LogForwardTargetColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	Name:             "name",
	Kind:             "kind",
	Enabled:          "enabled",
	LogTypes:         "log_types",
	TenantScope:      "tenant_scope",
	ScopeTenantIds:   "scope_tenant_ids",
	IncludeBodies:    "include_bodies",
	Settings:         "settings",
	SecretCiphertext: "secret_ciphertext",
	Revision:         "revision",
	EffectiveFrom:    "effective_from",
	LastSuccessAt:    "last_success_at",
	LastError:        "last_error",
	LastErrorParams:  "last_error_params",
	LastErrorAt:      "last_error_at",
	CreatedBy:        "created_by",
	UpdatedBy:        "updated_by",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
}

// NewLogForwardTargetDao creates and returns a new DAO object for table data access.
func NewLogForwardTargetDao(handlers ...gdb.ModelHandler) *LogForwardTargetDao {
	return &LogForwardTargetDao{
		group:    "default",
		table:    "log_forward_target",
		columns:  logForwardTargetColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *LogForwardTargetDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *LogForwardTargetDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *LogForwardTargetDao) Columns() LogForwardTargetColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *LogForwardTargetDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *LogForwardTargetDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *LogForwardTargetDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
