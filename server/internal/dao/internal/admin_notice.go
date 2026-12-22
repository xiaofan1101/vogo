// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminNoticeDao is the data access object for the table admin_notice.
type AdminNoticeDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  AdminNoticeColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// AdminNoticeColumns defines and stores column names for the table admin_notice.
type AdminNoticeColumns struct {
	SourceKind       string // 通知来源分类：公告、系统提醒或任务告警
	SourceKey        string // 系统事件幂等标识，弱引用；允许源事件清理后失联
	DeliverySettings string // 首次发布的渠道与短信模板变量配置；发布后修改不重复投递，补发时按它投递
	Id               string //
	TenantId         string //
	Title            string //
	Content          string //
	TextParams       string // 系统站内信（source_kind 为 system、task）标题和正文共用的参数：这两类的 title、content 存翻译编码，读出时按查看人的语言渲染；公告是用户填写的内容，不用这一列
	Type             string // 类型(1通知 2公告)
	Status           string //
	TargetType       string // 接收范围(all全部 users指定用户 depts指定部门含下级 roles指定角色)
	TargetIds        string // 指定的接收用户、部门或角色ID数组，弱引用；发布时展开成账号，已停用或删除的不产生接收人
	PublishedAt      string //
	Remark           string //
	CreatedBy        string //
	UpdatedBy        string //
	DeletedBy        string //
	CreatedAt        string //
	UpdatedAt        string //
	DeletedAt        string //
	DeleteBatchId    string // 所属主记录删除批次；独立删除为空
}

// adminNoticeColumns holds the columns for the table admin_notice.
var adminNoticeColumns = AdminNoticeColumns{
	SourceKind:       "source_kind",
	SourceKey:        "source_key",
	DeliverySettings: "delivery_settings",
	Id:               "id",
	TenantId:         "tenant_id",
	Title:            "title",
	Content:          "content",
	TextParams:       "text_params",
	Type:             "type",
	Status:           "status",
	TargetType:       "target_type",
	TargetIds:        "target_ids",
	PublishedAt:      "published_at",
	Remark:           "remark",
	CreatedBy:        "created_by",
	UpdatedBy:        "updated_by",
	DeletedBy:        "deleted_by",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
	DeletedAt:        "deleted_at",
	DeleteBatchId:    "delete_batch_id",
}

// NewAdminNoticeDao creates and returns a new DAO object for table data access.
func NewAdminNoticeDao(handlers ...gdb.ModelHandler) *AdminNoticeDao {
	return &AdminNoticeDao{
		group:    "default",
		table:    "admin_notice",
		columns:  adminNoticeColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminNoticeDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminNoticeDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminNoticeDao) Columns() AdminNoticeColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminNoticeDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminNoticeDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminNoticeDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
