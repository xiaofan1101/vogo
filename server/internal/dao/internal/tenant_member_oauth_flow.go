// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberOauthFlowDao is the data access object for the table tenant_member_oauth_flow.
type TenantMemberOauthFlowDao struct {
	table    string                       // table is the underlying table name of the DAO.
	group    string                       // group is the database configuration group name of the current DAO.
	columns  TenantMemberOauthFlowColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler           // handlers for customized model modification.
}

// TenantMemberOauthFlowColumns defines and stores column names for the table tenant_member_oauth_flow.
type TenantMemberOauthFlowColumns struct {
	Id                  string //
	TenantId            string // 可信租户；ORM 显式携带并使用事务 RLS
	ProviderId          string //
	ConfigVersion       string //
	PlatformAppVersion  string //
	StateHash           string //
	BrowserHash         string //
	CompletionChallenge string //
	EntryHash           string //
	ResultHash          string //
	Purpose             string //
	Scene               string //
	MemberId            string //
	SessionVersion      string //
	SessionHash         string //
	QrSessionId         string //
	Origin              string //
	ReturnPath          string //
	Status              string //
	PrivateCipher       string //
	ExpiresAt           string //
	ResultExpiresAt     string //
	CreatedAt           string //
}

// tenantMemberOauthFlowColumns holds the columns for the table tenant_member_oauth_flow.
var tenantMemberOauthFlowColumns = TenantMemberOauthFlowColumns{
	Id:                  "id",
	TenantId:            "tenant_id",
	ProviderId:          "provider_id",
	ConfigVersion:       "config_version",
	PlatformAppVersion:  "platform_app_version",
	StateHash:           "state_hash",
	BrowserHash:         "browser_hash",
	CompletionChallenge: "completion_challenge",
	EntryHash:           "entry_hash",
	ResultHash:          "result_hash",
	Purpose:             "purpose",
	Scene:               "scene",
	MemberId:            "member_id",
	SessionVersion:      "session_version",
	SessionHash:         "session_hash",
	QrSessionId:         "qr_session_id",
	Origin:              "origin",
	ReturnPath:          "return_path",
	Status:              "status",
	PrivateCipher:       "private_cipher",
	ExpiresAt:           "expires_at",
	ResultExpiresAt:     "result_expires_at",
	CreatedAt:           "created_at",
}

// NewTenantMemberOauthFlowDao creates and returns a new DAO object for table data access.
func NewTenantMemberOauthFlowDao(handlers ...gdb.ModelHandler) *TenantMemberOauthFlowDao {
	return &TenantMemberOauthFlowDao{
		group:    "default",
		table:    "tenant_member_oauth_flow",
		columns:  tenantMemberOauthFlowColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberOauthFlowDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberOauthFlowDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberOauthFlowDao) Columns() TenantMemberOauthFlowColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberOauthFlowDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberOauthFlowDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberOauthFlowDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
