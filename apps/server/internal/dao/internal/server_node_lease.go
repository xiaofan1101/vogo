// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ServerNodeLeaseDao is the data access object for the table server_node_lease.
type ServerNodeLeaseDao struct {
	table    string                 // table is the underlying table name of the DAO.
	group    string                 // group is the database configuration group name of the current DAO.
	columns  ServerNodeLeaseColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler     // handlers for customized model modification.
}

// ServerNodeLeaseColumns defines and stores column names for the table server_node_lease.
type ServerNodeLeaseColumns struct {
	NodeId      string //
	InstanceId  string //
	Hostname    string //
	PodName     string //
	PodUid      string //
	Ip          string //
	LeaseUntil  string //
	LastRenewAt string //
	CreatedAt   string //
	UpdatedAt   string //
}

// serverNodeLeaseColumns holds the columns for the table server_node_lease.
var serverNodeLeaseColumns = ServerNodeLeaseColumns{
	NodeId:      "node_id",
	InstanceId:  "instance_id",
	Hostname:    "hostname",
	PodName:     "pod_name",
	PodUid:      "pod_uid",
	Ip:          "ip",
	LeaseUntil:  "lease_until",
	LastRenewAt: "last_renew_at",
	CreatedAt:   "created_at",
	UpdatedAt:   "updated_at",
}

// NewServerNodeLeaseDao creates and returns a new DAO object for table data access.
func NewServerNodeLeaseDao(handlers ...gdb.ModelHandler) *ServerNodeLeaseDao {
	return &ServerNodeLeaseDao{
		group:    "default",
		table:    "server_node_lease",
		columns:  serverNodeLeaseColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ServerNodeLeaseDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ServerNodeLeaseDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ServerNodeLeaseDao) Columns() ServerNodeLeaseColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ServerNodeLeaseDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ServerNodeLeaseDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ServerNodeLeaseDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
