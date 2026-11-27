package devtool

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
)

// ========== 数据库表发现 ==========

// GenTableListReq 获取数据库表列表（未导入的）
type GenTableListReq struct {
	g.Meta    `path:"/table/list" method:"get" tags:"代码生成" summary:"获取数据库表列表"`
	TableName string `json:"tableName" v:"max-length:255#表名不能超过255个字符"`
}

type GenTableListRes []GenTableItem

type GenTableItem struct {
	TableName    string `json:"tableName"`
	TableComment string `json:"tableComment"`
}

// GenSchemaListReq 获取数据库 Schema 列表
type GenSchemaListReq struct {
	g.Meta `path:"/schema/list" method:"get" tags:"代码生成" summary:"获取数据库 Schema 列表"`
}

type GenSchemaListRes []GenSchemaItem

type GenSchemaItem struct {
	SchemaName string `json:"schemaName"`
}

// GenColumnListReq 获取表的列信息
type GenColumnListReq struct {
	g.Meta    `path:"/column/list" method:"get" tags:"代码生成" summary:"获取表列信息"`
	TableName string `json:"tableName" v:"required|max-length:255#表名不能为空|表名不能超过255个字符"`
	Schema    string `json:"schema" v:"max-length:64#Schema 不能超过64个字符" d:"shared"`
}

type GenColumnListRes []GenColumnItem

type GenColumnItem struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	SqlType    string `json:"sqlType"`
	Length     int64  `json:"length"`
	GoType     string `json:"goType"`
	TsType     string `json:"tsType"`
	Comment    string `json:"comment"`
	IsNullable bool   `json:"isNullable"`
	IsPrimary  bool   `json:"isPrimary"`
	Index      string `json:"index"`
}

// GenCreateTableReq 可视化建表
type GenCreateTableReq struct {
	g.Meta       `path:"/create-table" method:"post" tags:"代码生成" summary:"可视化建表"`
	SchemaName   string                 `json:"schemaName" v:"max-length:64#Schema 不能超过64个字符" d:"shared"`
	TableName    string                 `json:"tableName" v:"required|max-length:63#表名不能为空|表名不能超过63个字符"`
	TableComment string                 `json:"tableComment" v:"max-length:4096#表注释不能超过4096个字符"`
	Columns      []GenCreateTableColumn `json:"columns" v:"required|max-length:128#字段不能为空|字段不能超过128个"`
}

type GenCreateTableColumn struct {
	Name         string `json:"name" v:"required|max-length:63#字段名不能为空|字段名不能超过63个字符"`
	SqlType      string `json:"sqlType" v:"required|max-length:64#字段类型不能为空|字段类型不能超过64个字符"`
	Comment      string `json:"comment" v:"max-length:1024#字段注释不能超过1024个字符"`
	IsPrimary    bool   `json:"isPrimary"`
	Nullable     bool   `json:"nullable"`
	DefaultValue string `json:"defaultValue" v:"max-length:1024#默认值不能超过1024个字符"`
}

type GenCreateTableRes struct {
	TableName string `json:"tableName"`
}

// ========== 配置管理 ==========

// GenCodesListReq 获取已保存的生成配置列表
type GenCodesListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"代码生成" summary:"生成配置列表"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	GenType   int    `json:"genType"`
	VarName   string `json:"varName" v:"max-length:255#实体名称不能超过255个字符"`
	GenStatus int    `json:"genStatus" d:"-1"`
}

type GenCodesListRes struct {
	Items []GenCodesItem `json:"items"`
	Total int            `json:"total"`
}

type GenCodesItem struct {
	Id           int64  `json:"id,string"`
	GenType      int    `json:"genType"`
	GenTemplate  int    `json:"genTemplate"`
	VarName      string `json:"varName"`
	DbName       string `json:"dbName"`
	TableName    string `json:"tableName"`
	TableComment string `json:"tableComment"`
	ModuleName   string `json:"moduleName"`
	BusinessName string `json:"businessName"`
	GenStatus    int    `json:"genStatus"`
	CreatedAt    string `json:"createdAt"`
}

// GenDetailReq 获取生成配置详情
type GenDetailReq struct {
	g.Meta `path:"/detail" method:"get" tags:"代码生成" summary:"获取生成配置详情"`
	Id     int64 `json:"id" v:"required#ID不能为空"`
}

type GenDetailRes struct {
	Id            int64       `json:"id,string"`
	GenType       int         `json:"genType"`
	GenTemplate   int         `json:"genTemplate"`
	VarName       string      `json:"varName"`
	Options       *gjson.Json `json:"options"`
	DbName        string      `json:"dbName"`
	TableName     string      `json:"tableName"`
	TableComment  string      `json:"tableComment"`
	ModuleName    string      `json:"moduleName"`
	BusinessName  string      `json:"businessName"`
	SchemaName    string      `json:"schemaName"`
	MasterColumns *gjson.Json `json:"masterColumns"`
	GenStatus     int         `json:"genStatus"`
	CreatedAt     string      `json:"createdAt"`
}

// GenCodesEditReq 保存/更新生成配置
type GenCodesEditReq struct {
	g.Meta        `path:"/edit" method:"post" tags:"代码生成" summary:"保存生成配置"`
	Id            int64  `json:"id"`
	GenType       int    `json:"genType" v:"required#生成类型不能为空"`
	GenTemplate   int    `json:"genTemplate"`
	VarName       string `json:"varName" v:"max-length:255#实体名称不能超过255个字符"`
	DbName        string `json:"dbName" v:"max-length:128#数据库连接名不能超过128个字符" d:"default"`
	TableName     string `json:"tableName" v:"required|max-length:255#表名不能为空|表名不能超过255个字符"`
	TableComment  string `json:"tableComment" v:"max-length:255#表注释不能超过255个字符"`
	ModuleName    string `json:"moduleName" v:"required|max-length:64#模块名不能为空|模块名不能超过64个字符"`
	BusinessName  string `json:"businessName" v:"required|max-length:64#业务名称不能为空|业务名称不能超过64个字符"`
	SchemaName    string `json:"schemaName" v:"max-length:64#Schema 不能超过64个字符" d:"shared"`
	Options       string `json:"options" v:"required|max-length:524288#生成选项不能为空|生成选项不能超过524288个字符"`
	MasterColumns string `json:"masterColumns" v:"max-length:524288#字段配置不能超过524288个字符"`
	Remark        string `json:"remark" v:"max-length:500#备注不能超过500个字符"`
}

// GenCodesEditRes 返回记录ID
type GenCodesEditRes struct {
	Id int64 `json:"id,string"`
}

// GenCodesDeleteReq 删除生成配置
type GenCodesDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"代码生成" summary:"删除生成配置"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的配置|单次批量操作最多支持100项"`
}

type GenCodesDeleteRes struct{}

// ========== 字段同步 ==========

// GenSyncColumnsReq 同步表字段
type GenSyncColumnsReq struct {
	g.Meta `path:"/sync-columns" method:"post" tags:"代码生成" summary:"同步表字段"`
	Id     int64 `json:"id" v:"required#ID不能为空"`
	Reset  bool  `json:"reset"` // true=重置为默认推断值，false=合并同步
}

type GenSyncColumnsRes struct{}

// ========== 代码预览与生成 ==========

// GenPreviewReq 预览生成代码（基于配置ID）
type GenPreviewReq struct {
	g.Meta `path:"/preview" method:"get" tags:"代码生成" summary:"预览生成代码"`
	Id     int64 `json:"id" v:"required#ID不能为空"`
}

type GenPreviewRes struct {
	Files []GenPreviewFile `json:"files"`
}

type GenPreviewFile struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

// GenExecuteReq 执行代码生成（基于配置ID）
type GenExecuteReq struct {
	g.Meta `path:"/execute" method:"post" tags:"代码生成" summary:"执行代码生成" transaction:"service"`
	Id     int64 `json:"id" v:"required#ID不能为空"`
}

type GenExecuteRes struct {
	Files []string `json:"files"`
}

// ========== 选项数据 ==========

// GenSelectsReq 获取选项数据（表单组件/查询方式/字典类型等）
type GenSelectsReq struct {
	g.Meta `path:"/selects" method:"get" tags:"代码生成" summary:"获取选项数据"`
}

type GenSelectOption struct {
	Value interface{} `json:"value"`
	Label string      `json:"label"`
}

type GenSelectsRes struct {
	GenTypes    []GenSelectOption `json:"genTypes"`
	FormModes   []GenSelectOption `json:"formModes"`
	FormRoles   []GenSelectOption `json:"formRoles"`
	QueryWheres []GenSelectOption `json:"queryWheres"`
	TableAligns []GenSelectOption `json:"tableAligns"`
	DictTypes   []GenSelectOption `json:"dictTypes"`
}
