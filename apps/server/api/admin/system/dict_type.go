package system

import "github.com/gogf/gf/v2/frame/g"

// DictTypeListReq 字典类型列表请求
type DictTypeListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"字典类型管理" summary:"获取字典类型列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Name          string `json:"name" v:"max-length:64#dict.name_too_long"`
	Type          string `json:"type" v:"max-length:64#dict.type_code_too_long"`
	Status        int    `json:"status"`
}

// DictTypeListRes 字典类型列表响应
type DictTypeListRes struct {
	Items []DictTypeItem `json:"items"`
	Total int            `json:"total"`
}

// DictTypeItem 字典类型项
type DictTypeItem struct {
	AuditInfo
	Id     int64  `json:"id,string"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Status int    `json:"status"`
	Remark string `json:"remark"`
	// IsBuiltin 内置字典不能删除、改编码或停用；Inherited 是继承的平台字典，只读。
	IsBuiltin bool `json:"isBuiltin"`
	Inherited bool `json:"inherited"`
}

// DictTypeEditReq 字典类型编辑请求（创建/更新）
type DictTypeEditReq struct {
	g.Meta `path:"/edit" method:"post" tags:"字典类型管理" summary:"创建或更新字典类型" transaction:"service"`
	Id     int64  `json:"id"`
	Name   string `json:"name" v:"required|max-length:64#dict.name_required|dict.name_too_long"`
	Type   string `json:"type" v:"required|max-length:64|regex:^[a-z][a-z0-9_]{0,63}$#dict.type_code_required|dict.type_code_too_long|dict.type_code_format"`
	Status int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// DictTypeEditRes 字典类型编辑响应
type DictTypeEditRes struct{}

// DictTypeDeleteReq 字典类型删除请求
type DictTypeDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"字典类型管理" summary:"删除字典类型" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#dict.delete_types_required|common.batch_limit"`
}

// DictTypeDeleteRes 字典类型删除响应
type DictTypeDeleteRes struct{}

// DictTypeStatusReq 字典类型状态修改请求
type DictTypeStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"字典类型管理" summary:"修改字典类型状态" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#dict.types_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// DictTypeStatusRes 字典类型状态修改响应
type DictTypeStatusRes struct{}

// DictTypeExportReq 导出字典请求
type DictTypeExportReq struct {
	g.Meta `path:"/export" method:"post" tags:"字典类型管理" summary:"导出字典及字典项"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#dict.export_required|common.batch_limit"`
}

// DictTypeExportRes 导出字典响应，内容可直接作为导入文件
type DictTypeExportRes struct {
	Dictionaries []DictTransferType `json:"dictionaries"`
}

// DictTransferType 导入导出文件里的字典，按编码识别
type DictTransferType struct {
	Type   string             `json:"type" v:"max-length:64#dict.type_code_too_long"`
	Name   string             `json:"name" v:"max-length:64#dict.name_too_long"`
	Status int                `json:"status"`
	Remark string             `json:"remark" v:"max-length:500#common.remark_too_long"`
	Items  []DictTransferItem `json:"items" v:"max-length:1000#dict.import_items_too_many"`
}

// DictTransferItem 导入导出文件里的字典项，按值识别
type DictTransferItem struct {
	Label     string `json:"label" v:"max-length:128#dict.label_too_long"`
	Value     string `json:"value" v:"max-length:128#dict.value_too_long"`
	CssClass  string `json:"cssClass" v:"max-length:128#dict.css_class_too_long"`
	ListClass string `json:"listClass" v:"max-length:128#dict.list_class_too_long"`
	IsDefault bool   `json:"isDefault"`
	Status    int    `json:"status"`
	Sort      int    `json:"sort"`
	Remark    string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// DictTypeImportReq 导入字典请求
type DictTypeImportReq struct {
	g.Meta       `path:"/import" method:"post" tags:"字典类型管理" summary:"导入字典及字典项" transaction:"service"`
	Dictionaries []DictTransferType `json:"dictionaries" v:"required|max-length:100#dict.import_empty|dict.import_types_too_many"`
}

// DictTypeImportRes 导入字典响应
type DictTypeImportRes struct {
	Types int `json:"types"`
	Items int `json:"items"`
}
