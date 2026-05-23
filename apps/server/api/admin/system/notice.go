package system

import "github.com/gogf/gf/v2/frame/g"

// NoticeListReq 通知公告列表请求
type NoticeListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"通知公告管理" summary:"获取通知公告列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Title    string `json:"title"`
	Type     int    `json:"type"`
	Status   int    `json:"status"`
}

// NoticeListRes 通知公告列表响应
type NoticeListRes struct {
	Items []NoticeItem `json:"items"`
	Total int          `json:"total"`
}

// NoticeItem 通知公告项
type NoticeItem struct {
	Id        int64  `json:"id,string"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Type      int    `json:"type"`
	Status    int    `json:"status"`
	Sort      int    `json:"sort"`
	Remark    string `json:"remark"`
	CreatedAt string `json:"createdAt"`
}

// NoticeEditReq 通知公告编辑请求（创建/更新）
type NoticeEditReq struct {
	g.Meta  `path:"/edit" method:"post" tags:"通知公告管理" summary:"创建或更新通知公告"`
	Id      int64  `json:"id"`
	Title   string `json:"title" v:"required#标题不能为空"`
	Content string `json:"content"`
	Type    int    `json:"type" d:"1"`
	Status  int    `json:"status" d:"1"`
	Sort    int    `json:"sort" d:"0"`
	Remark  string `json:"remark"`
}

// NoticeEditRes 通知公告编辑响应
type NoticeEditRes struct{}

// NoticeDeleteReq 通知公告删除请求
type NoticeDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"通知公告管理" summary:"删除通知公告"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的通知公告"`
}

// NoticeDeleteRes 通知公告删除响应
type NoticeDeleteRes struct{}

// NoticeStatusReq 通知公告状态修改请求
type NoticeStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"通知公告管理" summary:"修改通知公告状态"`
	Id     int64 `json:"id" v:"required#通知公告ID不能为空"`
	Status int   `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// NoticeStatusRes 通知公告状态修改响应
type NoticeStatusRes struct{}
