package system

import "github.com/gogf/gf/v2/frame/g"

// DictDataListReq 字典数据列表请求
type DictDataListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	Value       string `json:"value" v:"max-length:200"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`
	g.Meta      `path:"/list" method:"get" tags:"字典数据管理" summary:"获取字典数据列表"`
	Page        int    `json:"page" d:"1" v:"min:1"`
	PageSize    int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	DictType    string `json:"dictType" v:"max-length:64#字典类型编码最长 64 位"`
	Label       string `json:"label" v:"max-length:128#字典标签最长 128 个字符"`
	Status      int    `json:"status"`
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
	DictType  string `json:"dictType" v:"required|max-length:64|regex:^[a-z][a-z0-9_]{0,63}$#字典类型不能为空|字典类型编码最长 64 位|字典类型编码只能包含小写字母、数字和下划线，以字母开头，最长 64 位"`
	Label     string `json:"label" v:"required|max-length:128#字典标签不能为空|字典标签最长 128 个字符"`
	Value     string `json:"value" v:"required|max-length:128#字典值不能为空|字典值最长 128 个字符"`
	CssClass  string `json:"cssClass" v:"max-length:128#样式最长 128 个字符"`
	ListClass string `json:"listClass" v:"max-length:128#回显样式最长 128 个字符"`
	IsDefault bool   `json:"isDefault"`
	Status    int    `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort      int    `json:"sort" d:"0"`
	Remark    string `json:"remark" v:"max-length:500#备注最长 500 个字符"`
}

// DictDataEditRes 字典数据编辑响应
type DictDataEditRes struct{}

// DictDataDeleteReq 字典数据删除请求
type DictDataDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"字典数据管理" summary:"删除字典数据" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的字典数据|单次批量操作最多支持 100 项"`
}

// DictDataDeleteRes 字典数据删除响应
type DictDataDeleteRes struct{}

// DictDataStatusReq 字典数据状态修改请求
type DictDataStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"字典数据管理" summary:"修改字典数据状态" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择字典数据|单次批量操作最多支持 100 项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// DictDataStatusRes 字典数据状态修改响应
type DictDataStatusRes struct{}

// DictOptionsReq 页面下拉框和标签使用的字典选项，登录即可读取。
type DictOptionsReq struct {
	g.Meta `path:"/options" method:"get" tags:"字典数据管理" summary:"获取字典选项"`
	// Types 为逗号分隔的字典类型编码，一次最多 20 个。
	Types string `json:"types" v:"required|max-length:1300#字典类型不能为空|请指定 1 到 20 个字典类型"`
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
