// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// BotUserLinkDao is the data access object for the table bot_user_link.
type BotUserLinkDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  BotUserLinkColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// BotUserLinkColumns defines and stores column names for the table bot_user_link.
type BotUserLinkColumns struct {
	Id             string //
	TenantId       string //
	Platform       string //
	Scope          string // 平台用户编号的适用范围：飞书、Lark 是 App ID，企业微信、钉钉是企业编号（没填时是应用标识）
	UserId         string // 后台账号弱引用，账号永久删除后可失联，90天后清理
	PlatformUserId string // 平台用户编号；空串表示查过、没找到
	ContactHash    string // 查找时手机号和邮箱的哈希；账号改了手机号或邮箱后重新查
	MissCount      string // 这次查找平台回答查无此人的次数；企业微信出错太多会停用查找接口，按范围和时间累计
	CheckedAt      string //
	CreatedAt      string //
	UpdatedAt      string //
}

// botUserLinkColumns holds the columns for the table bot_user_link.
var botUserLinkColumns = BotUserLinkColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	Platform:       "platform",
	Scope:          "scope",
	UserId:         "user_id",
	PlatformUserId: "platform_user_id",
	ContactHash:    "contact_hash",
	MissCount:      "miss_count",
	CheckedAt:      "checked_at",
	CreatedAt:      "created_at",
	UpdatedAt:      "updated_at",
}

// NewBotUserLinkDao creates and returns a new DAO object for table data access.
func NewBotUserLinkDao(handlers ...gdb.ModelHandler) *BotUserLinkDao {
	return &BotUserLinkDao{
		group:    "default",
		table:    "bot_user_link",
		columns:  botUserLinkColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *BotUserLinkDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *BotUserLinkDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *BotUserLinkDao) Columns() BotUserLinkColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *BotUserLinkDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *BotUserLinkDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *BotUserLinkDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
