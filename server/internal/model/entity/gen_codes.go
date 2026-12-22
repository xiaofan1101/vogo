// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// GenCodes is the golang structure for table gen_codes.
type GenCodes struct {
	Id            int64       `json:"id"             orm:"id"             description:""`
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:""`
	GenType       int         `json:"gen_type"       orm:"gen_type"       description:"生成类型: 10=增删改查列表 11=关系树列表"`
	GenTemplate   int         `json:"gen_template"   orm:"gen_template"   description:"生成模板: 0=default"`
	VarName       string      `json:"var_name"       orm:"var_name"       description:"实体命名(PascalCase)"`
	Options       *gjson.Json `json:"options"        orm:"options"        description:"配置选项JSON"`
	DbName        string      `json:"db_name"        orm:"db_name"        description:"数据库配置名称"`
	TableName     string      `json:"table_name"     orm:"table_name"     description:"数据库表名"`
	TableComment  string      `json:"table_comment"  orm:"table_comment"  description:"表注释"`
	ModuleName    string      `json:"module_name"    orm:"module_name"    description:"模块名称"`
	BusinessName  string      `json:"business_name"  orm:"business_name"  description:"业务名称"`
	SchemaName    string      `json:"schema_name"    orm:"schema_name"    description:"Schema名称"`
	MasterColumns *gjson.Json `json:"master_columns" orm:"master_columns" description:"主表字段配置JSON数组"`
	GenStatus     int         `json:"gen_status"     orm:"gen_status"     description:"生成状态: 0=未生成 1=已生成"`
	MenuId        int64       `json:"menu_id"        orm:"menu_id"        description:"本配置生成并登记的页面菜单 ID，0 表示尚未生成；再次生成只更新这个菜单及其按钮"`
	Remark        string      `json:"remark"         orm:"remark"         description:""`
	CreatedBy     int64       `json:"created_by"     orm:"created_by"     description:""`
	UpdatedBy     int64       `json:"updated_by"     orm:"updated_by"     description:""`
	DeletedBy     int64       `json:"deleted_by"     orm:"deleted_by"     description:""`
	CreatedAt     *gtime.Time `json:"created_at"     orm:"created_at"     description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"     orm:"updated_at"     description:""`
	DeletedAt     *gtime.Time `json:"deleted_at"     orm:"deleted_at"     description:""`
}
