// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// CmsArticleDao is the data access object for the table cms_article.
type CmsArticleDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  CmsArticleColumns  // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// CmsArticleColumns defines and stores column names for the table cms_article.
type CmsArticleColumns struct {
	Id             string //
	TenantId       string //
	CategoryId     string //
	Title          string //
	Slug           string //
	Summary        string //
	Content        string //
	Cover          string //
	Type           string //
	Status         string //
	Sort           string //
	SeoTitle       string //
	SeoKeywords    string //
	SeoDescription string //
	Remark         string //
	PublishedAt    string //
	CreatedBy      string //
	UpdatedBy      string //
	DeletedBy      string //
	CreatedAt      string //
	UpdatedAt      string //
	DeletedAt      string //
}

// cmsArticleColumns holds the columns for the table cms_article.
var cmsArticleColumns = CmsArticleColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	CategoryId:     "category_id",
	Title:          "title",
	Slug:           "slug",
	Summary:        "summary",
	Content:        "content",
	Cover:          "cover",
	Type:           "type",
	Status:         "status",
	Sort:           "sort",
	SeoTitle:       "seo_title",
	SeoKeywords:    "seo_keywords",
	SeoDescription: "seo_description",
	Remark:         "remark",
	PublishedAt:    "published_at",
	CreatedBy:      "created_by",
	UpdatedBy:      "updated_by",
	DeletedBy:      "deleted_by",
	CreatedAt:      "created_at",
	UpdatedAt:      "updated_at",
	DeletedAt:      "deleted_at",
}

// NewCmsArticleDao creates and returns a new DAO object for table data access.
func NewCmsArticleDao(handlers ...gdb.ModelHandler) *CmsArticleDao {
	return &CmsArticleDao{
		group:    "default",
		table:    "cms_article",
		columns:  cmsArticleColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *CmsArticleDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *CmsArticleDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *CmsArticleDao) Columns() CmsArticleColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *CmsArticleDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *CmsArticleDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *CmsArticleDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
