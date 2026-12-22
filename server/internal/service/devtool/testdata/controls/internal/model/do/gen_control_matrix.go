// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// GenControlMatrix is the golang structure of table gen_control_matrix for DAO operations like Where/Data.
type GenControlMatrix struct {
	g.Meta       `orm:"table:gen_control_matrix, do:true"`
	Id           any         // 主键
	TenantId     any         // 租户
	Name         any         // 名称
	SmallValue   any         // 小整数
	Quantity     any         // 数量
	BigValue     any         // 大整数
	Price        any         // 单价
	Memo         any         // 说明
	Body         any         // 正文
	Icon         any         // 图标
	Color        any         // 颜色
	Enabled      any         // 启用
	Active       any         // 生效
	Rating       any         // 评分
	Day          *gtime.Time // 日期
	StartedAt    *gtime.Time // 开始时间
	ZonedAt      *gtime.Time // 时刻
	State        any         // 状态
	Choice       any         // 单选
	States       *gjson.Json // 多选
	Choices      *gjson.Json // 多选框
	UserId       any         // 用户
	Users        *gjson.Json // 用户组
	DeptId       any         // 部门
	AreaId       any         // 路径
	Photo        any         // 照片
	Photos       *gjson.Json // 相册
	FileId       any         // 文件
	Files        *gjson.Json // 附件
	Payload      *gjson.Json // 内容
	Phone        any         // 手机
	Email        any         // 邮箱
	Ip           any         // 地址
	IdentityCard any         // 证件
	Digits       any         // 正整数
	Amount       any         // 金额
	Order        any         // 顺序说明
	Keyword      any         // 短备注
	SmallSwitch  any         // 小整数开关
	Version      any         // 版本评分
	SmallState   any         // 小整数状态
	IntState     any         // 整数状态
	TextChoice   any         // 文本单选
	SmallChoice  any         // 小整数单选
	CreatedBy    any         // 创建人
	UpdatedBy    any         // 修改人
	DeletedBy    any         // 删除人
	CreatedAt    *gtime.Time // 创建时间
	UpdatedAt    *gtime.Time // 修改时间
	DeletedAt    *gtime.Time // 删除时间
}
