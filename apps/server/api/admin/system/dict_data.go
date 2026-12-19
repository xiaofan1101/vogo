package system

import "github.com/gogf/gf/v2/frame/g"

// DictDataListReq 字典数据列表请求
type DictDataListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Value         string `json:"value" v:"max-length:200#dict.value_filter_too_long"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"字典数据管理" summary:"获取字典数据列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	DictType      string `json:"dictType" v:"max-length:64#dict.type_code_too_long"`
	Label         string `json:"label" v:"max-length:128#dict.label_too_long"`
	Status        int    `json:"status"`
}

// DictDataListRes 字典数据列表响应
type DictDataListRes struct {
	Items []DictDataItem `json:"items"`
	Total int            `json:"total"`
	// Builtin 所属字典是内置字典，只能改显示；Inherited 字典项来自平台，只读。
	Builtin   bool `json:"builtin"`
	Inherited bool `json:"inherited"`
}

// DictDataItem 字典数据项
type DictDataItem struct {
	AuditInfo
	Id        int64  `json:"id,string"`
	DictType  string `json:"dictType"`
	Label     string `json:"label"`
	Value     string `json:"value"`
	CssClass  string `json:"cssClass"`
	ListClass string `json:"listClass"`
	IsDefault bool   `json:"isDefault"`
	Status    int    `json:"status"`
	Sort      int    `json:"sort"`
	Remark    string `json:"remark"`
}

// DictDataEditReq 字典数据编辑请求（创建/更新）
type DictDataEditReq struct {
	g.Meta    `path:"/edit" method:"post" tags:"字典数据管理" summary:"创建或更新字典数据" transaction:"service"`
	Id        int64  `json:"id"`
	DictType  string `json:"dictType" v:"required|max-length:64|regex:^[a-z][a-z0-9_]{0,63}$#dict.type_required|dict.type_code_too_long|dict.type_code_format"`
	Label     string `json:"label" v:"required|max-length:128#dict.label_required|dict.label_too_long"`
	Value     string `json:"value" v:"required|max-length:128#dict.value_required|dict.value_too_long"`
	CssClass  string `json:"cssClass" v:"max-length:128#dict.css_class_too_long"`
	ListClass string `json:"listClass" v:"max-length:128#dict.list_class_too_long"`
	IsDefault bool   `json:"isDefault"`
	Status    int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort      *int   `json:"sort"`
	Remark    string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// DictDataEditRes 字典数据编辑响应
type DictDataEditRes struct{}

// DictDataDeleteReq 字典数据删除请求
type DictDataDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"字典数据管理" summary:"删除字典数据" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#dict.delete_items_required|common.batch_limit"`
}

// DictDataDeleteRes 字典数据删除响应
type DictDataDeleteRes struct{}

// DictDataStatusReq 字典数据状态修改请求
type DictDataStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"字典数据管理" summary:"修改字典数据状态" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#dict.items_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// DictDataStatusRes 字典数据状态修改响应
type DictDataStatusRes struct{}

// DictOptionsReq 页面下拉框和标签使用的字典选项，登录即可读取。
type DictOptionsReq struct {
	g.Meta `path:"/options" method:"get" tags:"字典数据管理" summary:"获取字典选项"`
	// Types 为逗号分隔的字典类型编码，一次最多 20 个。
	Types string `json:"types" v:"required|max-length:1300#dict.type_required|dict.types_count_invalid"`
}

// DictOption 字典选项
type DictOption struct {
	Label     string `json:"label"`
	Value     string `json:"value"`
	ListClass string `json:"listClass"`
	CssClass  string `json:"cssClass"`
	IsDefault bool   `json:"isDefault"`
}

// DictOptionsRes 按字典类型分组的选项；没有可用选项的类型返回空列表。
type DictOptionsRes struct {
	Items map[string][]DictOption `json:"items"`
}
