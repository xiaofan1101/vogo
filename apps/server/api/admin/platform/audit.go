package platform

import "github.com/gogf/gf/v2/frame/g"

// PlatformAuditListReq 平台审计日志列表请求
type PlatformAuditListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"平台审计" summary:"获取平台审计日志"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Module    string `json:"module"`
	Action    string `json:"action"`
	TargetId  string `json:"targetId"`
	TraceId   string `json:"traceId"`
	BeginTime string `json:"beginTime"`
	EndTime   string `json:"endTime"`
}

// PlatformAuditListRes 平台审计日志列表响应
type PlatformAuditListRes struct {
	Items []PlatformAuditItem `json:"items"`
	Total int                 `json:"total"`
}

// PlatformAuditItem 平台审计日志项
type PlatformAuditItem struct {
	Id         string `json:"id"`
	Module     string `json:"module"`
	Action     string `json:"action"`
	TargetId   string `json:"targetId"`
	ActorId    int64  `json:"actorId,string"`
	ActorName  string `json:"actorName"`
	TraceId    string `json:"traceId"`
	BeforeData string `json:"beforeData"`
	AfterData  string `json:"afterData"`
	CreatedAt  string `json:"createdAt"`
}
