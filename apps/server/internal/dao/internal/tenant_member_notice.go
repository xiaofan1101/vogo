// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberNoticeDao is the data access object for the table tenant_member_notice.
type TenantMemberNoticeDao struct {
	table    string                    // table is the underlying table name of the DAO.
	group    string                    // group is the database configuration group name of the current DAO.
	columns  TenantMemberNoticeColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler        // handlers for customized model modification.
}

// TenantMemberNoticeColumns defines and stores column names for the table tenant_member_notice.
type TenantMemberNoticeColumns struct {
	Id            string //
	TenantId      string //
	Title         string //
	Content       string //
	TextParams    string // 系统消息（source_kind 为 system）标题和正文共用的参数：这类消息的 title、content 存翻译编码，读出时按查看人的语言渲染；商家发布的通知是用户填写的内容，不用这一列
	SourceKind    string // 消息来源：announcement 是商家发布的通知（用户填写的内容），system 是系统写的安全提醒等（title、content 存翻译编码）
	TargetType    string //
	TargetIds     string //
	Status        string //
	PublishedAt   string //
	Sort          string //
	Remark        string //
	CreatedBy     string //
	UpdatedBy     string //
	DeletedBy     string //
	CreatedAt     string //
	UpdatedAt     string //
	DeletedAt     string //
	DeleteBatchId string // 所属主记录删除批次；独立删除为空
}

// tenantMemberNoticeColumns holds the columns for the table tenant_member_notice.
var tenantMemberNoticeColumns = TenantMemberNoticeColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	Title:         "title",
	Content:       "content",
	TextParams:    "text_params",
	SourceKind:    "source_kind",
	TargetType:    "target_type",
	TargetIds:     "target_ids",
	Status:        "status",
	PublishedAt:   "published_at",
	Sort:          "sort",
	Remark:        "remark",
	CreatedBy:     "created_by",
	UpdatedBy:     "updated_by",
	DeletedBy:     "deleted_by",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
	DeletedAt:     "deleted_at",
	DeleteBatchId: "delete_batch_id",
}

// NewTenantMemberNoticeDao creates and returns a new DAO object for table data access.
func NewTenantMemberNoticeDao(handlers ...gdb.ModelHandler) *TenantMemberNoticeDao {
	return &TenantMemberNoticeDao{
		group:    "default",
		table:    "tenant_member_notice",
		columns:  tenantMemberNoticeColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberNoticeDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberNoticeDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberNoticeDao) Columns() TenantMemberNoticeColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberNoticeDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberNoticeDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberNoticeDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
