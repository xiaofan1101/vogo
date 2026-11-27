package system

import "github.com/gogf/gf/v2/frame/g"

// PostListReq 岗位列表请求
type PostListReq struct {
	Filters     string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	Code        string `json:"code" v:"max-length:200"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40"`
	CreatedTo   string `json:"createdTo" v:"max-length:40"`
	g.Meta      `path:"/list" method:"get" tags:"岗位管理" summary:"获取岗位列表"`
	Page        int    `json:"page" d:"1" v:"min:1"`
	PageSize    int    `json:"pageSize" d:"10" v:"min:1|max:1000"`
	Name        string `json:"name" v:"max-length:64#岗位名称不能超过64个字符"`
	Status      int    `json:"status"`
}

// PostListRes 岗位列表响应
type PostListRes struct {
	Items []PostItem `json:"items"`
	Total int        `json:"total"`
}

// PostItem 岗位项
type PostItem struct {
	AuditInfo
	Id     int64  `json:"id,string"`
	Name   string `json:"name"`
	Code   string `json:"code"`
	Status int    `json:"status"`
	Sort   int    `json:"sort"`
	Remark string `json:"remark"`
}

// PostEditReq 岗位编辑请求（创建/更新）
type PostEditReq struct {
	g.Meta `path:"/edit" method:"post" tags:"岗位管理" summary:"创建或更新岗位"`
	Id     int64  `json:"id"`
	Name   string `json:"name" v:"required|max-length:64#岗位名称不能为空|岗位名称不能超过64个字符"`
	Code   string `json:"code" v:"required|max-length:64#岗位编码不能为空|岗位编码不能超过64个字符"`
	Status int    `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort   int    `json:"sort" d:"0"`
	Remark string `json:"remark" v:"max-length:500#备注不能超过500个字符"`
}

// PostEditRes 岗位编辑响应
type PostEditRes struct{}

// PostDeleteReq 岗位删除请求
type PostDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"岗位管理" summary:"删除岗位"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的岗位|单次批量操作最多支持 100 项"`
}

// PostDeleteRes 岗位删除响应
type PostDeleteRes struct{}

// PostStatusReq 岗位状态修改请求
type PostStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"岗位管理" summary:"修改岗位状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择岗位|单次批量操作最多支持 100 项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// PostStatusRes 岗位状态修改响应
type PostStatusRes struct{}
