// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantDao is the data access object for the table tenant.
type TenantDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  TenantColumns      // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// TenantColumns defines and stores column names for the table tenant.
type TenantColumns struct {
	Id                  string //
	Name                string //
	Status              string // 状态: 1启用 2停用 3已过期 4宽限期
	Remark              string //
	CreatedAt           string //
	UpdatedAt           string //
	PackageId           string // 关联套餐ID
	ContactName         string // 联系人姓名
	ContactPhone        string // 联系人电话
	ContactEmail        string // 联系人邮箱
	Domain              string // 独立域名
	ExpireAt            string // 到期时间
	GraceDays           string // 宽限天数
	Sort                string // 排序
	CreatedBy           string //
	UpdatedBy           string //
	DeletedBy           string //
	DeletedAt           string //
	ArchiveStatus       string // 归档状态: active/archived/purging/purged
	ArchivedAt          string // 归档完成时间
	PurgeAfter          string // 允许清理租户数据的最早时间
	QuotaMaxUsers       string // 用户数配额覆盖值；为空时用套餐的值，0 表示不限
	QuotaMaxStorage     string // 存储配额覆盖值；为空时用套餐的值，0 表示不限
	QuotaRateLimitScale string // 后台限流倍率（1-1000，租户额度=每账号额度×倍率）；为空时用默认倍率 10
}

// tenantColumns holds the columns for the table tenant.
var tenantColumns = TenantColumns{
	Id:                  "id",
	Name:                "name",
	Status:              "status",
	Remark:              "remark",
	CreatedAt:           "created_at",
	UpdatedAt:           "updated_at",
	PackageId:           "package_id",
	ContactName:         "contact_name",
	ContactPhone:        "contact_phone",
	ContactEmail:        "contact_email",
	Domain:              "domain",
	ExpireAt:            "expire_at",
	GraceDays:           "grace_days",
	Sort:                "sort",
	CreatedBy:           "created_by",
	UpdatedBy:           "updated_by",
	DeletedBy:           "deleted_by",
	DeletedAt:           "deleted_at",
	ArchiveStatus:       "archive_status",
	ArchivedAt:          "archived_at",
	PurgeAfter:          "purge_after",
	QuotaMaxUsers:       "quota_max_users",
	QuotaMaxStorage:     "quota_max_storage",
	QuotaRateLimitScale: "quota_rate_limit_scale",
}

// NewTenantDao creates and returns a new DAO object for table data access.
func NewTenantDao(handlers ...gdb.ModelHandler) *TenantDao {
	return &TenantDao{
		group:    "default",
		table:    "tenant",
		columns:  tenantColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantDao) Columns() TenantColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
