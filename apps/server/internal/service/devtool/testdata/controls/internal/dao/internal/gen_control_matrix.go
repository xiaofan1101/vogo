// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// GenControlMatrixDao is the data access object for the table gen_control_matrix.
type GenControlMatrixDao struct {
	table    string                  // table is the underlying table name of the DAO.
	group    string                  // group is the database configuration group name of the current DAO.
	columns  GenControlMatrixColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler      // handlers for customized model modification.
}

// GenControlMatrixColumns defines and stores column names for the table gen_control_matrix.
type GenControlMatrixColumns struct {
	Id           string // 主键
	TenantId     string // 租户
	Name         string // 名称
	SmallValue   string // 小整数
	Quantity     string // 数量
	BigValue     string // 大整数
	Price        string // 单价
	Memo         string // 说明
	Body         string // 正文
	Icon         string // 图标
	Color        string // 颜色
	Enabled      string // 启用
	Active       string // 生效
	Rating       string // 评分
	Day          string // 日期
	StartedAt    string // 开始时间
	ZonedAt      string // 时刻
	State        string // 状态
	Choice       string // 单选
	States       string // 多选
	Choices      string // 多选框
	UserId       string // 用户
	Users        string // 用户组
	DeptId       string // 部门
	AreaId       string // 路径
	Photo        string // 照片
	Photos       string // 相册
	FileId       string // 文件
	Files        string // 附件
	Payload      string // 内容
	Phone        string // 手机
	Email        string // 邮箱
	Ip           string // 地址
	IdentityCard string // 证件
	Digits       string // 正整数
	Amount       string // 金额
	Order        string // 顺序说明
	Keyword      string // 短备注
	SmallSwitch  string // 小整数开关
	Version      string // 版本评分
	SmallState   string // 小整数状态
	IntState     string // 整数状态
	TextChoice   string // 文本单选
	SmallChoice  string // 小整数单选
	CreatedBy    string // 创建人
	UpdatedBy    string // 修改人
	DeletedBy    string // 删除人
	CreatedAt    string // 创建时间
	UpdatedAt    string // 修改时间
	DeletedAt    string // 删除时间
}

// genControlMatrixColumns holds the columns for the table gen_control_matrix.
var genControlMatrixColumns = GenControlMatrixColumns{
	Id:           "id",
	TenantId:     "tenant_id",
	Name:         "name",
	SmallValue:   "small_value",
	Quantity:     "quantity",
	BigValue:     "big_value",
	Price:        "price",
	Memo:         "memo",
	Body:         "body",
	Icon:         "icon",
	Color:        "color",
	Enabled:      "enabled",
	Active:       "active",
	Rating:       "rating",
	Day:          "day",
	StartedAt:    "started_at",
	ZonedAt:      "zoned_at",
	State:        "state",
	Choice:       "choice",
	States:       "states",
	Choices:      "choices",
	UserId:       "user_id",
	Users:        "users",
	DeptId:       "dept_id",
	AreaId:       "area_id",
	Photo:        "photo",
	Photos:       "photos",
	FileId:       "file_id",
	Files:        "files",
	Payload:      "payload",
	Phone:        "phone",
	Email:        "email",
	Ip:           "ip",
	IdentityCard: "identity_card",
	Digits:       "digits",
	Amount:       "amount",
	Order:        "order",
	Keyword:      "keyword",
	SmallSwitch:  "small_switch",
	Version:      "version",
	SmallState:   "small_state",
	IntState:     "int_state",
	TextChoice:   "text_choice",
	SmallChoice:  "small_choice",
	CreatedBy:    "created_by",
	UpdatedBy:    "updated_by",
	DeletedBy:    "deleted_by",
	CreatedAt:    "created_at",
	UpdatedAt:    "updated_at",
	DeletedAt:    "deleted_at",
}

// NewGenControlMatrixDao creates and returns a new DAO object for table data access.
func NewGenControlMatrixDao(handlers ...gdb.ModelHandler) *GenControlMatrixDao {
	return &GenControlMatrixDao{
		group:    "default",
		table:    "gen_control_matrix",
		columns:  genControlMatrixColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *GenControlMatrixDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *GenControlMatrixDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *GenControlMatrixDao) Columns() GenControlMatrixColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *GenControlMatrixDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *GenControlMatrixDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *GenControlMatrixDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
