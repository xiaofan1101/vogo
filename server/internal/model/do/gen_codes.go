// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// GenCodes is the golang structure of table gen_codes for DAO operations like Where/Data.
type GenCodes struct {
	g.Meta        `orm:"table:gen_codes, do:true"`
	Id            any         //
	TenantId      any         //
	GenType       any         // 生成类型: 10=增删改查列表 11=关系树列表
	GenTemplate   any         // 生成模板: 0=default
	VarName       any         // 实体命名(PascalCase)
	Options       *gjson.Json // 配置选项JSON
	DbName        any         // 数据库配置名称
	TableName     any         // 数据库表名
	TableComment  any         // 表注释
	ModuleName    any         // 模块名称
	BusinessName  any         // 业务名称
	SchemaName    any         // Schema名称
	MasterColumns *gjson.Json // 主表字段配置JSON数组
	GenStatus     any         // 生成状态: 0=未生成 1=已生成
	MenuId        any         // 本配置生成并登记的页面菜单 ID，0 表示尚未生成；再次生成只更新这个菜单及其按钮
	Remark        any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	DeletedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
}
