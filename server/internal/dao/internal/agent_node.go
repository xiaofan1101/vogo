// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AgentNodeDao is the data access object for the table agent_node.
type AgentNodeDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  AgentNodeColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// AgentNodeColumns defines and stores column names for the table agent_node.
type AgentNodeColumns struct {
	Id                     string //
	TenantId               string //
	RuntimeEnvironmentId   string //
	MachineId              string // 宿主机器稳定标识，同一机器上的不同 Agent 实例共享
	AgentType              string //
	AgentId                string // 具体 Agent 实例标识，同一机器可运行多个不同类型或同类型实例
	Name                   string //
	TokenId                string //
	SecretHash             string // 完整 Bearer token 的 SHA-256 哈希，不保存明文凭证
	Hostname               string //
	Ip                     string //
	Version                string //
	Os                     string //
	Arch                   string //
	Labels                 string //
	Capabilities           string //
	Scripts                string // Agent 注册时报的内置脚本说明（类型、名称、参数清单、内容摘要），只能按名称启动这些脚本
	TotalSlots             string //
	AvailableSlots         string //
	ConfigRevision         string //
	Status                 string //
	DrainRequested         string // 管理员要求排空；Agent 停机时自己报的排空只记在 status，重启后不保留
	RegisteredAt           string //
	LastSeenAt             string //
	CredentialExpiresAt    string //
	CertificateFingerprint string //
	CreatedBy              string //
	UpdatedBy              string //
	DeletedBy              string //
	CreatedAt              string //
	UpdatedAt              string //
	DeletedAt              string //
	HostDisks              string // 所在机器最近一次上报的磁盘分区：[{mountPoint, device, fsType, total, used, usedPercent, own}]，own 是程序目录所在的分区，不留历史
	HostDisksAt            string // host_disks 的采集时间，从未采到时为空
}

// agentNodeColumns holds the columns for the table agent_node.
var agentNodeColumns = AgentNodeColumns{
	Id:                     "id",
	TenantId:               "tenant_id",
	RuntimeEnvironmentId:   "runtime_environment_id",
	MachineId:              "machine_id",
	AgentType:              "agent_type",
	AgentId:                "agent_id",
	Name:                   "name",
	TokenId:                "token_id",
	SecretHash:             "secret_hash",
	Hostname:               "hostname",
	Ip:                     "ip",
	Version:                "version",
	Os:                     "os",
	Arch:                   "arch",
	Labels:                 "labels",
	Capabilities:           "capabilities",
	Scripts:                "scripts",
	TotalSlots:             "total_slots",
	AvailableSlots:         "available_slots",
	ConfigRevision:         "config_revision",
	Status:                 "status",
	DrainRequested:         "drain_requested",
	RegisteredAt:           "registered_at",
	LastSeenAt:             "last_seen_at",
	CredentialExpiresAt:    "credential_expires_at",
	CertificateFingerprint: "certificate_fingerprint",
	CreatedBy:              "created_by",
	UpdatedBy:              "updated_by",
	DeletedBy:              "deleted_by",
	CreatedAt:              "created_at",
	UpdatedAt:              "updated_at",
	DeletedAt:              "deleted_at",
	HostDisks:              "host_disks",
	HostDisksAt:            "host_disks_at",
}

// NewAgentNodeDao creates and returns a new DAO object for table data access.
func NewAgentNodeDao(handlers ...gdb.ModelHandler) *AgentNodeDao {
	return &AgentNodeDao{
		group:    "default",
		table:    "agent_node",
		columns:  agentNodeColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AgentNodeDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AgentNodeDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AgentNodeDao) Columns() AgentNodeColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AgentNodeDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AgentNodeDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AgentNodeDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
