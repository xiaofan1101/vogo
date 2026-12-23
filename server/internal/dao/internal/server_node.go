// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ServerNodeDao is the data access object for the table server_node.
type ServerNodeDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  ServerNodeColumns  // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// ServerNodeColumns defines and stores column names for the table server_node.
type ServerNodeColumns struct {
	NodeId                 string //
	InstanceId             string //
	Hostname               string //
	PodName                string //
	PodUid                 string //
	Ip                     string //
	Version                string //
	BuildCommit            string //
	BuiltAt                string //
	StartedAt              string //
	MasterKeys             string // 本节点主密钥目录里的本地主密钥：[{fingerprint, generatedAt}]，不含密钥内容
	MasterKeySyncPublicKey string // 本进程同步主密钥用的临时 ML-KEM-1024 封装公钥（base64），解封私钥只在进程内存里
	MasterKeySyncSignature string // 节点号、实例标识和封装公钥的 HMAC（由配置文件里的 jwt.accessSecret 派生的密钥），发送方核对后才发主密钥
	MasterKeysReportedAt   string //
	LeaseUntil             string //
	LastRenewAt            string //
	CreatedAt              string //
	UpdatedAt              string //
	MasterKeyProbe         string // 本节点最近一次主密钥探测的状态、失败项、原因编码和主密钥标识，不含密钥内容
	MasterKeyProbedAt      string // 本节点最近一次主密钥探测完成时间，未上报时为空
	HostDisks              string // 所在机器最近一次采集的磁盘分区：[{mountPoint, device, fsType, total, used, usedPercent, own}]，own 是程序目录所在的分区，不留历史
	HostDisksAt            string // host_disks 的采集时间，从未采到时为空
}

// serverNodeColumns holds the columns for the table server_node.
var serverNodeColumns = ServerNodeColumns{
	NodeId:                 "node_id",
	InstanceId:             "instance_id",
	Hostname:               "hostname",
	PodName:                "pod_name",
	PodUid:                 "pod_uid",
	Ip:                     "ip",
	Version:                "version",
	BuildCommit:            "build_commit",
	BuiltAt:                "built_at",
	StartedAt:              "started_at",
	MasterKeys:             "master_keys",
	MasterKeySyncPublicKey: "master_key_sync_public_key",
	MasterKeySyncSignature: "master_key_sync_signature",
	MasterKeysReportedAt:   "master_keys_reported_at",
	LeaseUntil:             "lease_until",
	LastRenewAt:            "last_renew_at",
	CreatedAt:              "created_at",
	UpdatedAt:              "updated_at",
	MasterKeyProbe:         "master_key_probe",
	MasterKeyProbedAt:      "master_key_probed_at",
	HostDisks:              "host_disks",
	HostDisksAt:            "host_disks_at",
}

// NewServerNodeDao creates and returns a new DAO object for table data access.
func NewServerNodeDao(handlers ...gdb.ModelHandler) *ServerNodeDao {
	return &ServerNodeDao{
		group:    "default",
		table:    "server_node",
		columns:  serverNodeColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ServerNodeDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ServerNodeDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ServerNodeDao) Columns() ServerNodeColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ServerNodeDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ServerNodeDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ServerNodeDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
