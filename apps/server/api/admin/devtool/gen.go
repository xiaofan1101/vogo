package devtool

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
)

// ========== 数据库表发现 ==========

// GenTableListReq 获取数据库表列表（未导入的）
type GenTableListReq struct {
	g.Meta    `path:"/table/list" method:"get" tags:"代码生成" summary:"获取数据库表列表"`
	TableName string `json:"tableName"`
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
	TableName string `json:"tableName" v:"required#表名不能为空"`
	Schema    string `json:"schema" d:"shared"`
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
	SchemaName   string                 `json:"schemaName" d:"shared"`
	TableName    string                 `json:"tableName" v:"required#表名不能为空"`
	TableComment string                 `json:"tableComment"`
	Columns      []GenCreateTableColumn `json:"columns" v:"required#字段不能为空"`
}

type GenCreateTableColumn struct {
	Name         string `json:"name" v:"required#字段名不能为空"`
	SqlType      string `json:"sqlType" v:"required#字段类型不能为空"`
	Comment      string `json:"comment"`
	IsPrimary    bool   `json:"isPrimary"`
	Nullable     bool   `json:"nullable"`
	DefaultValue string `json:"defaultValue"`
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
	VarName   string `json:"varName"`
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
	VarName       string `json:"varName"`
	DbName        string `json:"dbName" d:"default"`
	TableName     string `json:"tableName" v:"required#表名不能为空"`
	TableComment  string `json:"tableComment"`
	ModuleName    string `json:"moduleName" v:"required#模块名不能为空"`
	BusinessName  string `json:"businessName" v:"required#业务名称不能为空"`
	SchemaName    string `json:"schemaName" d:"shared"`
	Options       string `json:"options" v:"required#生成选项不能为空"`
	MasterColumns string `json:"masterColumns"`
	Remark        string `json:"remark"`
}

// GenCodesEditRes 返回记录ID
type GenCodesEditRes struct {
	Id int64 `json:"id,string"`
}

// GenCodesDeleteReq 删除生成配置
type GenCodesDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"代码生成" summary:"删除生成配置"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的配置"`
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
