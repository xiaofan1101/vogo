// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberNoticeRecipientDao is the data access object for the table tenant_member_notice_recipient.
type TenantMemberNoticeRecipientDao struct {
	table    string                             // table is the underlying table name of the DAO.
	group    string                             // group is the database configuration group name of the current DAO.
	columns  TenantMemberNoticeRecipientColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler                 // handlers for customized model modification.
}

// TenantMemberNoticeRecipientColumns defines and stores column names for the table tenant_member_notice_recipient.
type TenantMemberNoticeRecipientColumns struct {
	Id            string //
	TenantId      string //
	NoticeId      string //
	MemberId      string //
	IsRead        string //
	ReadAt        string //
	DeletedBy     string //
	CreatedAt     string //
	UpdatedAt     string //
	DeletedAt     string //
	DeleteBatchId string // 所属主记录删除批次；独立删除为空
}

// tenantMemberNoticeRecipientColumns holds the columns for the table tenant_member_notice_recipient.
var tenantMemberNoticeRecipientColumns = TenantMemberNoticeRecipientColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	NoticeId:      "notice_id",
	MemberId:      "member_id",
	IsRead:        "is_read",
	ReadAt:        "read_at",
	DeletedBy:     "deleted_by",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
	DeletedAt:     "deleted_at",
	DeleteBatchId: "delete_batch_id",
}

// NewTenantMemberNoticeRecipientDao creates and returns a new DAO object for table data access.
func NewTenantMemberNoticeRecipientDao(handlers ...gdb.ModelHandler) *TenantMemberNoticeRecipientDao {
	return &TenantMemberNoticeRecipientDao{
		group:    "default",
		table:    "tenant_member_notice_recipient",
		columns:  tenantMemberNoticeRecipientColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberNoticeRecipientDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberNoticeRecipientDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberNoticeRecipientDao) Columns() TenantMemberNoticeRecipientColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberNoticeRecipientDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberNoticeRecipientDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberNoticeRecipientDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
