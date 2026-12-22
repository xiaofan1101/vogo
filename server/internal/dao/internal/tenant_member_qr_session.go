// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberQrSessionDao is the data access object for the table tenant_member_qr_session.
type TenantMemberQrSessionDao struct {
	table    string                       // table is the underlying table name of the DAO.
	group    string                       // group is the database configuration group name of the current DAO.
	columns  TenantMemberQrSessionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler           // handlers for customized model modification.
}

// TenantMemberQrSessionColumns defines and stores column names for the table tenant_member_qr_session.
type TenantMemberQrSessionColumns struct {
	Id                  string //
	TenantId            string // 可信租户；ORM 显式携带并使用事务 RLS
	ProviderId          string //
	ConfigVersion       string //
	ScanTicketHash      string //
	PollProofHash       string //
	CompletionChallenge string //
	ApprovedFlowId      string //
	Origin              string //
	DeviceHint          string //
	DisplayCode         string //
	Status              string //
	ExpiresAt           string //
	ConsumedAt          string //
	CreatedAt           string //
}

// tenantMemberQrSessionColumns holds the columns for the table tenant_member_qr_session.
var tenantMemberQrSessionColumns = TenantMemberQrSessionColumns{
	Id:                  "id",
	TenantId:            "tenant_id",
	ProviderId:          "provider_id",
	ConfigVersion:       "config_version",
	ScanTicketHash:      "scan_ticket_hash",
	PollProofHash:       "poll_proof_hash",
	CompletionChallenge: "completion_challenge",
	ApprovedFlowId:      "approved_flow_id",
	Origin:              "origin",
	DeviceHint:          "device_hint",
	DisplayCode:         "display_code",
	Status:              "status",
	ExpiresAt:           "expires_at",
	ConsumedAt:          "consumed_at",
	CreatedAt:           "created_at",
}

// NewTenantMemberQrSessionDao creates and returns a new DAO object for table data access.
func NewTenantMemberQrSessionDao(handlers ...gdb.ModelHandler) *TenantMemberQrSessionDao {
	return &TenantMemberQrSessionDao{
		group:    "default",
		table:    "tenant_member_qr_session",
		columns:  tenantMemberQrSessionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberQrSessionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberQrSessionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberQrSessionDao) Columns() TenantMemberQrSessionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberQrSessionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberQrSessionDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberQrSessionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
