// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysComputeAgentDao is the data access object for the table sys_compute_agent.
type SysComputeAgentDao struct {
	table    string                 // table is the underlying table name of the DAO.
	group    string                 // group is the database configuration group name of the current DAO.
	columns  SysComputeAgentColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler     // handlers for customized model modification.
}

// SysComputeAgentColumns defines and stores column names for the table sys_compute_agent.
type SysComputeAgentColumns struct {
	AgentId                string //
	Hostname               string //
	Version                string //
	Capabilities           string //
	CertificateFingerprint string //
	CertificatePem         string //
	AllowedIpCidrs         string //
	RegisterStatus         string //
	DispatchStatus         string //
	OnlineStatus           string //
	TotalSlots             string //
	AvailableSlots         string //
	LastSeenAt             string //
	RegisteredAt           string //
	UpdatedAt              string //
	ApprovedBy             string //
	ApprovedAt             string //
	DisabledAt             string //
	Remark                 string //
	AgentIp                string //
}

// sysComputeAgentColumns holds the columns for the table sys_compute_agent.
var sysComputeAgentColumns = SysComputeAgentColumns{
	AgentId:                "agent_id",
	Hostname:               "hostname",
	Version:                "version",
	Capabilities:           "capabilities",
	CertificateFingerprint: "certificate_fingerprint",
	CertificatePem:         "certificate_pem",
	AllowedIpCidrs:         "allowed_ip_cidrs",
	RegisterStatus:         "register_status",
	DispatchStatus:         "dispatch_status",
	OnlineStatus:           "online_status",
	TotalSlots:             "total_slots",
	AvailableSlots:         "available_slots",
	LastSeenAt:             "last_seen_at",
	RegisteredAt:           "registered_at",
	UpdatedAt:              "updated_at",
	ApprovedBy:             "approved_by",
	ApprovedAt:             "approved_at",
	DisabledAt:             "disabled_at",
	Remark:                 "remark",
	AgentIp:                "agent_ip",
}

// NewSysComputeAgentDao creates and returns a new DAO object for table data access.
func NewSysComputeAgentDao(handlers ...gdb.ModelHandler) *SysComputeAgentDao {
	return &SysComputeAgentDao{
		group:    "default",
		table:    "sys_compute_agent",
		columns:  sysComputeAgentColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysComputeAgentDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysComputeAgentDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysComputeAgentDao) Columns() SysComputeAgentColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysComputeAgentDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysComputeAgentDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysComputeAgentDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
