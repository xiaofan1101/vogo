package system

import "github.com/gogf/gf/v2/frame/g"

// DictTypeListReq 字典类型列表请求
type DictTypeListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`
	g.Meta      `path:"/list" method:"get" tags:"字典类型管理" summary:"获取字典类型列表"`
	Page        int    `json:"page" d:"1" v:"min:1"`
	PageSize    int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Status      int    `json:"status"`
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
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
	// IsBuiltin 内置字典不能删除、改编码或停用；Inherited 是继承的平台字典，只读。
	IsBuiltin bool `json:"isBuiltin"`
	Inherited bool `json:"inherited"`
}

// DictTypeEditReq 字典类型编辑请求（创建/更新）
type DictTypeEditReq struct {
	g.Meta `path:"/edit" method:"post" tags:"字典类型管理" summary:"创建或更新字典类型" transaction:"service"`
	Id     int64  `json:"id"`
	Name   string `json:"name" v:"required#字典名称不能为空"`
	Type   string `json:"type" v:"required|regex:^[a-z][a-z0-9_]{0,63}$#字典类型编码不能为空|字典类型编码只能包含小写字母、数字和下划线，以字母开头，最长 64 位"`
	Status int    `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort   int    `json:"sort" d:"0"`
	Remark string `json:"remark"`
}

// DictTypeEditRes 字典类型编辑响应
type DictTypeEditRes struct{}

// DictTypeDeleteReq 字典类型删除请求
type DictTypeDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"字典类型管理" summary:"删除字典类型" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的字典类型"`
}

// DictTypeDeleteRes 字典类型删除响应
type DictTypeDeleteRes struct{}

// DictTypeStatusReq 字典类型状态修改请求
type DictTypeStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"字典类型管理" summary:"修改字典类型状态" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required#请选择字典类型"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// DictTypeStatusRes 字典类型状态修改响应
type DictTypeStatusRes struct{}
