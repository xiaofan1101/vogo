package v1

import "github.com/gogf/gf/v2/frame/g"

// GenTableListReq 获取数据库表列表（未导入的）
type GenTableListReq struct {
	g.Meta    `path:"/table/list" method:"get" tags:"代码生成" summary:"获取数据库表列表"`
	TableName string `json:"tableName"`
}

// GenTableListRes 数据库表列表响应
type GenTableListRes []GenTableItem

// GenTableItem 数据库表项
type GenTableItem struct {
	TableName    string `json:"tableName"`
	TableComment string `json:"tableComment"`
}

// GenColumnListReq 获取表的列信息
type GenColumnListReq struct {
	g.Meta    `path:"/column/list" method:"get" tags:"代码生成" summary:"获取表列信息"`
	TableName string `json:"tableName" v:"required#表名不能为空"`
	Schema    string `json:"schema" d:"shared"`
}

// GenColumnListRes 表列信息响应
type GenColumnListRes []GenColumnItem

// GenColumnItem 列信息项
type GenColumnItem struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	GoType     string `json:"goType"`
	TsType     string `json:"tsType"`
	Comment    string `json:"comment"`
	IsNullable bool   `json:"isNullable"`
	IsPrimary  bool   `json:"isPrimary"`
}

// GenCodesListReq 获取已保存的生成配置列表
type GenCodesListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"代码生成" summary:"生成配置列表"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	TableName string `json:"tableName"`
}

// GenCodesListRes 生成配置列表响应
type GenCodesListRes struct {
	Items []GenCodesItem `json:"items"`
	Total int            `json:"total"`
}

// GenCodesItem 生成配置项
type GenCodesItem struct {
	Id           int64  `json:"id"`
	TableName    string `json:"tableName"`
	TableComment string `json:"tableComment"`
	ModuleName   string `json:"moduleName"`
	BusinessName string `json:"businessName"`
	SchemaName   string `json:"schemaName"`
	GenType      int    `json:"genType"`
	GenTemplate  string `json:"genTemplate"`
	Status       int    `json:"status"`
	CreatedAt    string `json:"createdAt"`
}

// GenCodesEditReq 保存/更新生成配置
type GenCodesEditReq struct {
	g.Meta        `path:"/edit" method:"post" tags:"代码生成" summary:"保存生成配置"`
	Id            int64  `json:"id"`
	TableName     string `json:"tableName" v:"required#表名不能为空"`
	TableComment  string `json:"tableComment"`
	ModuleName    string `json:"moduleName" v:"required#模块名不能为空"`
	BusinessName  string `json:"businessName" v:"required#业务名称不能为空"`
	SchemaName    string `json:"schemaName" d:"shared"`
	GenType       int    `json:"genType" d:"1"`
	GenTemplate   string `json:"genTemplate" d:"crud"`
	Options       string `json:"options"`
	MasterColumns string `json:"masterColumns"`
	Remark        string `json:"remark"`
}

// GenCodesEditRes 保存生成配置响应
type GenCodesEditRes struct{}

// GenCodesDeleteReq 删除生成配置
type GenCodesDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"代码生成" summary:"删除生成配置"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的配置"`
}

// GenCodesDeleteRes 删除生成配置响应
type GenCodesDeleteRes struct{}

// GenPreviewReq 预览生成代码
type GenPreviewReq struct {
	g.Meta    `path:"/preview" method:"get" tags:"代码生成" summary:"预览生成代码"`
	TableName string `json:"tableName" v:"required#表名不能为空"`
	Module    string `json:"module" v:"required#模块名不能为空"`
	Comment   string `json:"comment"`
	Schema    string `json:"schema" d:"shared"`
}

// GenPreviewRes 预览生成代码响应
type GenPreviewRes struct {
	Files []GenPreviewFile `json:"files"`
}

// GenPreviewFile 预览文件
type GenPreviewFile struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

// GenExecuteReq 执行代码生成（写入文件）
type GenExecuteReq struct {
	g.Meta    `path:"/execute" method:"post" tags:"代码生成" summary:"执行代码生成"`
	TableName string `json:"tableName" v:"required#表名不能为空"`
	Module    string `json:"module" v:"required#模块名不能为空"`
	Comment   string `json:"comment"`
	Schema    string `json:"schema" d:"shared"`
}

// GenExecuteRes 执行代码生成响应
type GenExecuteRes struct {
	Files []string `json:"files"`
}
