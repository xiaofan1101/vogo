// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminMenuDao is the data access object for the table admin_menu.
type AdminMenuDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  AdminMenuColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// AdminMenuColumns defines and stores column names for the table admin_menu.
type AdminMenuColumns struct {
	Id            string //
	TenantId      string //
	Pid           string // 父级ID
	Level         string // 层级深度
	TreePath      string // 关系路径
	Name          string // 菜单名称(路由名)
	Title         string // 菜单标题(显示名)
	Path          string // 路由路径
	Component     string // 组件路径
	Icon          string // 图标
	Type          string // 类型(1目录 2菜单 3按钮)
	AuthCode      string // 权限码
	Redirect      string // 重定向地址
	HideInMenu    string // 是否隐藏菜单
	AffixTab      string // 是否固定标签页
	KeepAlive     string // 是否缓存页面
	Link          string // 外链地址(新窗口打开)
	IframeSrc     string // 内嵌页面地址
	Status        string //
	Sort          string //
	Remark        string //
	CreatedBy     string //
	UpdatedBy     string //
	DeletedBy     string //
	CreatedAt     string //
	UpdatedAt     string //
	DeletedAt     string //
	DeleteBatchId string // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}

// adminMenuColumns holds the columns for the table admin_menu.
var adminMenuColumns = AdminMenuColumns{
	Id:            "id",
	TenantId:      "tenant_id",
	Pid:           "pid",
	Level:         "level",
	TreePath:      "tree_path",
	Name:          "name",
	Title:         "title",
	Path:          "path",
	Component:     "component",
	Icon:          "icon",
	Type:          "type",
	AuthCode:      "auth_code",
	Redirect:      "redirect",
	HideInMenu:    "hide_in_menu",
	AffixTab:      "affix_tab",
	KeepAlive:     "keep_alive",
	Link:          "link",
	IframeSrc:     "iframe_src",
	Status:        "status",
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

// NewAdminMenuDao creates and returns a new DAO object for table data access.
func NewAdminMenuDao(handlers ...gdb.ModelHandler) *AdminMenuDao {
	return &AdminMenuDao{
		group:    "default",
		table:    "admin_menu",
		columns:  adminMenuColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminMenuDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminMenuDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminMenuDao) Columns() AdminMenuColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminMenuDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminMenuDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AdminMenuDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
