package system

import "github.com/gogf/gf/v2/frame/g"

// PostListReq 岗位列表请求
type PostListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Code          string `json:"code" v:"max-length:200#post.code_filter_too_long"`
	CreatedFrom   string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo     string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta        `path:"/list" method:"get" tags:"岗位管理" summary:"获取岗位列表"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:1000#common.page_size_too_small|common.page_size_max_1000"`
	Name          string `json:"name" v:"max-length:64#post.name_too_long"`
	Status        int    `json:"status"`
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
	Name   string `json:"name" v:"required|max-length:64#post.name_required|post.name_too_long"`
	Code   string `json:"code" v:"required|max-length:64#post.code_required|post.code_too_long"`
	Status int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Sort   *int   `json:"sort"`
	Remark string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// PostEditRes 岗位编辑响应
type PostEditRes struct{}

// PostDeleteReq 岗位删除请求
type PostDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"岗位管理" summary:"删除岗位"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#post.delete_ids_required|common.batch_limit"`
}

// PostDeleteRes 岗位删除响应
type PostDeleteRes struct{}

// PostStatusReq 岗位状态修改请求
type PostStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"岗位管理" summary:"修改岗位状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#post.ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// PostStatusRes 岗位状态修改响应
type PostStatusRes struct{}
