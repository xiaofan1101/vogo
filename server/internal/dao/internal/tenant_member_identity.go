// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberIdentityDao is the data access object for the table tenant_member_identity.
type TenantMemberIdentityDao struct {
	table    string                      // table is the underlying table name of the DAO.
	group    string                      // group is the database configuration group name of the current DAO.
	columns  TenantMemberIdentityColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler          // handlers for customized model modification.
}

// TenantMemberIdentityColumns defines and stores column names for the table tenant_member_identity.
type TenantMemberIdentityColumns struct {
	Id                  string //
	TenantId            string // 可信租户；ORM 显式携带并使用事务 RLS
	MemberId            string //
	Provider            string //
	IdentityNamespace   string //
	Subject             string //
	UnionSubject        string //
	Status              string //
	LastProviderId      string //
	UpstreamGrantId     string //
	SecurityVersion     string //
	DisplayName         string //
	CredentialCipher    string //
	LastAuthenticatedAt string //
	CreatedAt           string //
	UpdatedAt           string //
	ReleasedAt          string // 会员删除满 30 天后释放这个第三方账号的时间：释放后不再占用，可以绑定给新会员，回收站恢复会员时没被别人绑定才能恢复；为空表示未释放
}

// tenantMemberIdentityColumns holds the columns for the table tenant_member_identity.
var tenantMemberIdentityColumns = TenantMemberIdentityColumns{
	Id:                  "id",
	TenantId:            "tenant_id",
	MemberId:            "member_id",
	Provider:            "provider",
	IdentityNamespace:   "identity_namespace",
	Subject:             "subject",
	UnionSubject:        "union_subject",
	Status:              "status",
	LastProviderId:      "last_provider_id",
	UpstreamGrantId:     "upstream_grant_id",
	SecurityVersion:     "security_version",
	DisplayName:         "display_name",
	CredentialCipher:    "credential_cipher",
	LastAuthenticatedAt: "last_authenticated_at",
	CreatedAt:           "created_at",
	UpdatedAt:           "updated_at",
	ReleasedAt:          "released_at",
}

// NewTenantMemberIdentityDao creates and returns a new DAO object for table data access.
func NewTenantMemberIdentityDao(handlers ...gdb.ModelHandler) *TenantMemberIdentityDao {
	return &TenantMemberIdentityDao{
		group:    "default",
		table:    "tenant_member_identity",
		columns:  tenantMemberIdentityColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberIdentityDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberIdentityDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberIdentityDao) Columns() TenantMemberIdentityColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberIdentityDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberIdentityDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberIdentityDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
