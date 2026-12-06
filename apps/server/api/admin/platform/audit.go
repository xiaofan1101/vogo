package platform

import "github.com/gogf/gf/v2/frame/g"

// PlatformAuditListReq 平台审计日志列表请求
type PlatformAuditListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"平台审计" summary:"获取平台审计日志"`
	Page      int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Module    string `json:"module" v:"max-length:64#platform.audit_module_too_long"`
	Action    string `json:"action" v:"max-length:64#platform.audit_action_too_long"`
	TargetId  string `json:"targetId" v:"max-length:128#platform.audit_target_id_too_long"`
	TraceId   string `json:"traceId" v:"max-length:128#platform.audit_trace_id_too_long"`
	BeginTime string `json:"beginTime" v:"max-length:40#common.created_from_invalid"`
	EndTime   string `json:"endTime" v:"max-length:40#common.created_to_invalid"`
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

// PlatformAuditTenantActivitiesReq 租户最近操作请求
type PlatformAuditTenantActivitiesReq struct {
	g.Meta   `path:"/tenant-activities" method:"get" tags:"平台审计" summary:"获取租户最近操作"`
	TenantId string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// PlatformAuditTenantActivitiesRes 租户最近操作响应
type PlatformAuditTenantActivitiesRes struct {
	Items []PlatformAuditActivityItem `json:"items"`
}

// PlatformAuditActivityItem 租户最近操作的一条记录
type PlatformAuditActivityItem struct {
	Id        string `json:"id"`
	Module    string `json:"module"`
	Action    string `json:"action"`
	ActorName string `json:"actorName"`
	CreatedAt string `json:"createdAt"`
}
