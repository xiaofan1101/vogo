package devtool

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
)

// ========== 数据库表发现 ==========

// GenTableListReq 获取数据库表列表（未导入的）
type GenTableListReq struct {
	g.Meta    `path:"/table/list" method:"get" tags:"代码生成" summary:"获取数据库表列表"`
	TableName string `json:"tableName" v:"max-length:255#devtool.table_name_too_long"`
}

type GenTableListRes []GenTableItem

type GenTableItem struct {
	TableName    string `json:"tableName"`
	TableComment string `json:"tableComment"`
}

// GenColumnListReq 获取表的列信息
type GenColumnListReq struct {
	g.Meta    `path:"/column/list" method:"get" tags:"代码生成" summary:"获取表列信息"`
	TableName string `json:"tableName" v:"required|max-length:46#devtool.table_name_required|devtool.table_name_rule"`
	Schema    string `json:"schema" v:"max-length:64#devtool.schema_too_long" d:"shared"`
}

type GenColumnListRes []GenColumnItem

type GenColumnItem struct {
	RefTable   string `json:"refTable"`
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
	TableName    string                 `json:"tableName" v:"required|max-length:46#devtool.table_name_required|devtool.table_name_rule"`
	TableComment string                 `json:"tableComment" v:"max-length:4096#devtool.table_comment_max_4096"`
	Columns      []GenCreateTableColumn `json:"columns" v:"required|max-length:128#devtool.columns_required|devtool.columns_too_many"`
}

type GenCreateTableColumn struct {
	Name         string `json:"name" v:"required|max-length:63#devtool.column_name_required|devtool.column_name_too_long"`
	SqlType      string `json:"sqlType" v:"required|max-length:64#devtool.column_type_required|devtool.column_type_too_long"`
	Comment      string `json:"comment" v:"max-length:1024#devtool.column_comment_max"`
	IsMultiValue bool   `json:"isMultiValue" dc:"jsonb 多值列，建表时自动建立 GIN 索引"`
	IsPrimary    bool   `json:"isPrimary"`
	Nullable     bool   `json:"nullable"`
	DefaultValue string `json:"defaultValue" v:"max-length:1024#devtool.default_value_too_long"`
}

type GenCreateTableRes struct {
	TableName string `json:"tableName"`
}

// ========== 配置管理 ==========

// GenCodesListReq 获取已保存的生成配置列表
type GenCodesListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"代码生成" summary:"生成配置列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	GenType       int    `json:"genType"`
	VarName       string `json:"varName" v:"max-length:255#devtool.var_name_too_long"`
	GenStatus     int    `json:"genStatus" d:"-1"`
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
	Id     int64 `json:"id" v:"required#devtool.id_required"`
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
	GenType       int    `json:"genType" v:"required#devtool.gen_type_required"`
	GenTemplate   int    `json:"genTemplate"`
	VarName       string `json:"varName" v:"max-length:255#devtool.var_name_too_long"`
	DbName        string `json:"dbName" v:"max-length:128#devtool.db_name_too_long" d:"default"`
	TableName     string `json:"tableName" v:"required|max-length:46#devtool.table_name_required|devtool.table_name_rule"`
	TableComment  string `json:"tableComment" v:"max-length:255#devtool.table_comment_max_255"`
	ModuleName    string `json:"moduleName" v:"required|max-length:64#devtool.module_name_required|devtool.module_name_too_long"`
	BusinessName  string `json:"businessName" v:"required|max-length:64#devtool.business_name_required|devtool.business_name_too_long"`
	SchemaName    string `json:"schemaName" v:"max-length:64#devtool.schema_too_long" d:"shared"`
	Options       string `json:"options" v:"required|max-length:524288#devtool.options_required|devtool.options_too_long"`
	MasterColumns string `json:"masterColumns" v:"max-length:524288#devtool.columns_config_too_long"`
	Remark        string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// GenCodesEditRes 返回记录ID
type GenCodesEditRes struct {
	Id int64 `json:"id,string"`
}

// GenCodesDeleteReq 删除生成配置
type GenCodesDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"代码生成" summary:"删除生成配置"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#devtool.delete_ids_required|common.batch_limit"`
}

type GenCodesDeleteRes struct{}

// ========== 字段同步 ==========

// GenSyncColumnsReq 同步表字段
type GenSyncColumnsReq struct {
	g.Meta `path:"/sync-columns" method:"post" tags:"代码生成" summary:"同步表字段"`
	Id     int64 `json:"id" v:"required#devtool.id_required"`
	Reset  bool  `json:"reset"` // true=重置为默认推断值，false=合并同步
}

type GenSyncColumnsRes struct{}

// ========== 代码预览与生成 ==========

// GenPreviewReq 预览生成代码（基于配置ID）
type GenPreviewReq struct {
	g.Meta `path:"/preview" method:"get" tags:"代码生成" summary:"预览生成代码"`
	Id     int64 `json:"id" v:"required#devtool.id_required"`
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
	Id     int64 `json:"id" v:"required#devtool.id_required"`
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

type GenReferenceTableOption struct {
	Value  string `json:"value"`
	Label  string `json:"label"`
	IsTree bool   `json:"isTree"`
}

type GenSelectsRes struct {
	GenTypes    []GenSelectOption         `json:"genTypes"`
	FormModes   []GenSelectOption         `json:"formModes"`
	FormRoles   []GenSelectOption         `json:"formRoles"`
	QueryWheres []GenSelectOption         `json:"queryWheres"`
	TableAligns []GenSelectOption         `json:"tableAligns"`
	DictTypes   []GenSelectOption         `json:"dictTypes"`
	RefTables   []GenReferenceTableOption `json:"refTables" dc:"字段配置「引用的表」能选的表：支持回收站的租户业务表，本表和「不是引用」由页面加上"`
}
