// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminIdentitySyncItemDao is the data access object for the table admin_identity_sync_item.
type AdminIdentitySyncItemDao struct {
	table    string                       // table is the underlying table name of the DAO.
	group    string                       // group is the database configuration group name of the current DAO.
	columns  AdminIdentitySyncItemColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler           // handlers for customized model modification.
}

// AdminIdentitySyncItemColumns defines and stores column names for the table admin_identity_sync_item.
type AdminIdentitySyncItemColumns struct {
	Id         string //
	TenantId   string // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	RunId      string // 同租户同步批次强关系，随批次保留 30 天并分批清理
	ObjectType string // user 后台账号或 department 部门
	ExternalId string // 来源内稳定对象 ID，改名移动不改变绑定
	Name       string // 显示名称
	Action     string // create、update、revoke、conflict、skip
	Reason     string // 脱敏后的冲突或状态原因
	TextParams string // reason 的参数：说明存翻译编码，读出时按查看人的语言渲染
	CreatedAt  string // 创建时间
}

// adminIdentitySyncItemColumns holds the columns for the table admin_identity_sync_item.
var adminIdentitySyncItemColumns = AdminIdentitySyncItemColumns{
	Id:         "id",
	TenantId:   "tenant_id",
	RunId:      "run_id",
	ObjectType: "object_type",
	ExternalId: "external_id",
	Name:       "name",
	Action:     "action",
	Reason:     "reason",
	TextParams: "text_params",
	CreatedAt:  "created_at",
}

// NewAdminIdentitySyncItemDao creates and returns a new DAO object for table data access.
func NewAdminIdentitySyncItemDao(handlers ...gdb.ModelHandler) *AdminIdentitySyncItemDao {
	return &AdminIdentitySyncItemDao{
		group:    "default",
		table:    "admin_identity_sync_item",
		columns:  adminIdentitySyncItemColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminIdentitySyncItemDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminIdentitySyncItemDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminIdentitySyncItemDao) Columns() AdminIdentitySyncItemColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminIdentitySyncItemDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminIdentitySyncItemDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminIdentitySyncItemDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
