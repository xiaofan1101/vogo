package platform

import "github.com/gogf/gf/v2/frame/g"

// PlatformAuditListReq 平台审计日志列表请求
type PlatformAuditListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"平台审计" summary:"获取平台审计日志"`
	Page      int    `json:"page" d:"1" v:"min:1"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Module    string `json:"module" v:"max-length:64#模块不能超过64个字符"`
	Action    string `json:"action" v:"max-length:64#操作不能超过64个字符"`
	TargetId  string `json:"targetId" v:"max-length:128#目标标识不能超过128个字符"`
	TraceId   string `json:"traceId" v:"max-length:128#追踪 ID 不能超过128个字符"`
	BeginTime string `json:"beginTime" v:"max-length:40#开始时间格式无效"`
	EndTime   string `json:"endTime" v:"max-length:40#结束时间格式无效"`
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
