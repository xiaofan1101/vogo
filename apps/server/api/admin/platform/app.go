package platform

import "github.com/gogf/gf/v2/frame/g"

// AppListReq 应用列表请求
type AppListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"应用管理" summary:"获取应用列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:1000"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	Status   int    `json:"status"`
}

// AppListRes 应用列表响应
type AppListRes struct {
	Items []AppItem `json:"items"`
	Total int       `json:"total"`
}

// AppItem 应用项
type AppItem struct {
	Id        int64  `json:"id,string"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	Type      string `json:"type"`
	Status    int    `json:"status"`
	Remark    string `json:"remark"`
	CreatedAt string `json:"createdAt"`
}

// AppEditReq 应用编辑请求
type AppEditReq struct {
	g.Meta `path:"/edit" method:"post" tags:"应用管理" summary:"创建或更新应用"`
	Id     int64  `json:"id"`
	Name   string `json:"name" v:"required#应用名称不能为空"`
	Code   string `json:"code" v:"required#应用编码不能为空"`
	Type   string `json:"type" d:"web"`
	Status int    `json:"status" d:"1"`
	Remark string `json:"remark"`
}

// AppEditRes 应用编辑响应
type AppEditRes struct{}

// AppDeleteReq 应用删除请求
type AppDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"应用管理" summary:"删除应用"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的应用"`
}

// AppDeleteRes 应用删除响应
type AppDeleteRes struct{}

// AppStatusReq 应用状态修改请求
type AppStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"应用管理" summary:"修改应用状态"`
	Id     int64 `json:"id" v:"required#应用ID不能为空"`
	Status int   `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// AppStatusRes 应用状态修改响应
type AppStatusRes struct{}
