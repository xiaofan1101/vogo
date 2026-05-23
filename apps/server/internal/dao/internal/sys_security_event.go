// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysSecurityEventDao is the data access object for the table sys_security_event.
type SysSecurityEventDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  SysSecurityEventColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// SysSecurityEventColumns defines and stores column names for the table sys_security_event.
type SysSecurityEventColumns struct {
	Id            string //
	TenantId      string //
	EventType     string //
	AttackType    string //
	RiskLevel     string //
	RiskScore     string //
	SourceIp      string //
	Username      string //
	UserId        string //
	Path          string //
	Method        string //
	UserAgent     string //
	Evidence      string //
	Status        string //
	MatchedRuleId string //
	HandledBy     string //
	HandledRemark string //
	HandledAt     string //
	CreatedAt     string //
}

// sysSecurityEventColumns holds the columns for the table sys_security_event.
var sysSecurityEventColumns = SysSecurityEventColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	EventType:     "event_type",
	AttackType:    "attack_type",
	RiskLevel:     "risk_level",
	RiskScore:     "risk_score",
	SourceIp:      "source_ip",
	Username:      "username",
	UserId:        "user_id",
	Path:          "path",
	Method:        "method",
	UserAgent:     "user_agent",
	Evidence:      "evidence",
	Status:        "status",
	MatchedRuleId: "matched_rule_id",
	HandledBy:     "handled_by",
	HandledRemark: "handled_remark",
	HandledAt:     "handled_at",
	CreatedAt:     "created_at",
}

// NewSysSecurityEventDao creates and returns a new DAO object for table data access.
func NewSysSecurityEventDao(handlers ...gdb.ModelHandler) *SysSecurityEventDao {
	return &SysSecurityEventDao{
		group:    "default",
		table:    "sys_security_event",
		columns:  sysSecurityEventColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysSecurityEventDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysSecurityEventDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysSecurityEventDao) Columns() SysSecurityEventColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysSecurityEventDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysSecurityEventDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysSecurityEventDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
