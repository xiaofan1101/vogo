// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// CmsBlockDao is the data access object for the table cms_block.
type CmsBlockDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  CmsBlockColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// CmsBlockColumns defines and stores column names for the table cms_block.
type CmsBlockColumns struct {
	Id             string //
	TenantId       string //
	PageSlug       string //
	Code           string //
	Title          string //
	Subtitle       string //
	Content        string //
	Image          string //
	LinkUrl        string //
	Extra          string //
	Status         string //
	Sort           string //
	Remark         string //
	CreatedBy      string //
	UpdatedBy      string //
	DeletedBy      string //
	CreatedAt      string //
	UpdatedAt      string //
	DeletedAt      string //
	DeleteParentId string // 软删除时的原父记录 ID，防止同名父记录重建后关联错位
}

// cmsBlockColumns holds the columns for the table cms_block.
var cmsBlockColumns = CmsBlockColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	PageSlug:       "page_slug",
	Code:           "code",
	Title:          "title",
	Subtitle:       "subtitle",
	Content:        "content",
	Image:          "image",
	LinkUrl:        "link_url",
	Extra:          "extra",
	Status:         "status",
	Sort:           "sort",
	Remark:         "remark",
	CreatedBy:      "created_by",
	UpdatedBy:      "updated_by",
	DeletedBy:      "deleted_by",
	CreatedAt:      "created_at",
	UpdatedAt:      "updated_at",
	DeletedAt:      "deleted_at",
	DeleteParentId: "delete_parent_id",
}

// NewCmsBlockDao creates and returns a new DAO object for table data access.
func NewCmsBlockDao(handlers ...gdb.ModelHandler) *CmsBlockDao {
	return &CmsBlockDao{
		group:    "default",
		table:    "cms_block",
		columns:  cmsBlockColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *CmsBlockDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *CmsBlockDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *CmsBlockDao) Columns() CmsBlockColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *CmsBlockDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *CmsBlockDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *CmsBlockDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
