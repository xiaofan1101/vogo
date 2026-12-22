// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberSmsChallengeDao is the data access object for the table tenant_member_sms_challenge.
type TenantMemberSmsChallengeDao struct {
	table    string                          // table is the underlying table name of the DAO.
	group    string                          // group is the database configuration group name of the current DAO.
	columns  TenantMemberSmsChallengeColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler              // handlers for customized model modification.
}

// TenantMemberSmsChallengeColumns defines and stores column names for the table tenant_member_sms_challenge.
type TenantMemberSmsChallengeColumns struct {
	Id               string //
	TenantId         string // 可信租户；ORM 显式携带并使用事务 RLS
	PhoneHash        string //
	KeyVersion       string //
	PhoneCipher      string //
	Purpose          string //
	Generation       string //
	CodeMac          string //
	BrowserChallenge string //
	MemberId         string //
	SessionVersion   string //
	SessionHash      string //
	ConfigVersion    string //
	Attempts         string //
	RequestId        string //
	SendLogId        string //
	DeliveryStatus   string //
	Status           string //
	OperationHash    string //
	ExpiresAt        string //
	ConsumedAt       string //
	CreatedAt        string //
}

// tenantMemberSmsChallengeColumns holds the columns for the table tenant_member_sms_challenge.
var tenantMemberSmsChallengeColumns = TenantMemberSmsChallengeColumns{
	Id:               "id",
	TenantId:         "tenant_id",
	PhoneHash:        "phone_hash",
	KeyVersion:       "key_version",
	PhoneCipher:      "phone_cipher",
	Purpose:          "purpose",
	Generation:       "generation",
	CodeMac:          "code_mac",
	BrowserChallenge: "browser_challenge",
	MemberId:         "member_id",
	SessionVersion:   "session_version",
	SessionHash:      "session_hash",
	ConfigVersion:    "config_version",
	Attempts:         "attempts",
	RequestId:        "request_id",
	SendLogId:        "send_log_id",
	DeliveryStatus:   "delivery_status",
	Status:           "status",
	OperationHash:    "operation_hash",
	ExpiresAt:        "expires_at",
	ConsumedAt:       "consumed_at",
	CreatedAt:        "created_at",
}

// NewTenantMemberSmsChallengeDao creates and returns a new DAO object for table data access.
func NewTenantMemberSmsChallengeDao(handlers ...gdb.ModelHandler) *TenantMemberSmsChallengeDao {
	return &TenantMemberSmsChallengeDao{
		group:    "default",
		table:    "tenant_member_sms_challenge",
		columns:  tenantMemberSmsChallengeColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberSmsChallengeDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberSmsChallengeDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberSmsChallengeDao) Columns() TenantMemberSmsChallengeColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberSmsChallengeDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberSmsChallengeDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberSmsChallengeDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
