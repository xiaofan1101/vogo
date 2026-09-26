package monitor

import "github.com/gogf/gf/v2/frame/g"

// OperLogListReq 操作日志列表请求
type OperLogListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"操作日志管理" summary:"获取操作日志列表"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	Status    int    `json:"status" v:"in:0,1,2,3" dc:"0不限，1成功，2失败，3结果待确认"`
	BeginTime string `json:"beginTime"`
	EndTime   string `json:"endTime"`
}

// OperLogListRes 操作日志列表响应
type OperLogListRes struct {
	Items []OperLogItem `json:"items"`
	Total int           `json:"total"`
}

// OperLogItem 操作日志项
type OperLogItem struct {
	Id           int64  `json:"id,string"`
	Title        string `json:"title"`
	Method       string `json:"method"`
	Url          string `json:"url"`
	Ip           string `json:"ip"`
	UserAgent    string `json:"userAgent"`
	RequestBody  string `json:"requestBody"`
	ResponseBody string `json:"responseBody"`
	Status       int    `json:"status"`
	Duration     int    `json:"duration"`
	UserId       int64  `json:"userId,string"`
	Username     string `json:"username"`
	CreatedAt    string `json:"createdAt"`
}

// OperLogDeleteReq 操作日志删除请求
type OperLogDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"操作日志管理" summary:"删除操作日志"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的日志"`
}

// OperLogDeleteRes 操作日志删除响应
type OperLogDeleteRes struct{}

// OperLogCleanReq 清空操作日志请求
type OperLogCleanReq struct {
	g.Meta `path:"/clean" method:"post" tags:"操作日志管理" summary:"清空操作日志"`
}

// OperLogCleanRes 清空操作日志响应
type OperLogCleanRes struct{}
