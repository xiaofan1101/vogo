package monitor

import "github.com/gogf/gf/v2/frame/g"

// OperLogListReq 操作日志列表请求
type OperLogListReq struct {
	g.Meta    `path:"/list" method:"get" tags:"操作日志管理" summary:"获取操作日志列表"`
	Page      int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Module    string `json:"module" v:"max-length:64#monitor.oper_module_invalid" dc:"模块编码，取值见模块列表接口；空表示不限"`
	Target    string `json:"target" v:"max-length:128#monitor.oper_target_too_long" dc:"操作对象编号，按变更涉及的对象精确匹配"`
	Username  string `json:"username" v:"max-length:64#auth.username_too_long"`
	Status    int    `json:"status" v:"in:0,1,2,3#common.status_invalid" dc:"0不限，1成功，2失败，3结果待确认"`
	BeginTime string `json:"beginTime" v:"max-length:40#common.created_from_invalid"`
	EndTime   string `json:"endTime" v:"max-length:40#common.created_to_invalid"`
}

// OperLogListRes 操作日志列表响应
type OperLogListRes struct {
	Items []OperLogItem `json:"items"`
	Total int           `json:"total"`
}

// OperLogItem 操作日志项
type OperLogItem struct {
	Id           int64    `json:"id,string"`
	Title        string   `json:"title"`
	Method       string   `json:"method"`
	Url          string   `json:"url"`
	Ip           string   `json:"ip"`
	UserAgent    string   `json:"userAgent"`
	RequestBody  string   `json:"requestBody"`
	ResponseBody string   `json:"responseBody"`
	ChangeDetail string   `json:"changeDetail" dc:"变更列表（JSON）：请求成功时业务交来的对象类型、编号、动作和改前改后；没有时为空"`
	TargetType   string   `json:"targetType" dc:"操作对象类型，按查看人的语言显示；没有时为空"`
	TargetIds    []string `json:"targetIds" dc:"操作对象编号"`
	TraceId      string   `json:"traceId" dc:"请求的链路编号"`
	Status       int      `json:"status"`
	Duration     int      `json:"duration"`
	UserId       int64    `json:"userId,string"`
	Username     string   `json:"username"`
	CreatedAt    string   `json:"createdAt"`
}

// OperLogModulesReq 操作日志模块列表请求：供列表页按模块筛选。
type OperLogModulesReq struct {
	g.Meta `path:"/modules" method:"get" tags:"操作日志管理" summary:"获取操作日志模块列表"`
}

// OperLogModulesRes 操作日志模块列表响应，按后台菜单顺序排列。
type OperLogModulesRes struct {
	Items []OperLogModuleItem `json:"items"`
}

// OperLogModuleItem 操作日志的一个模块：编码和按查看人语言显示的名称。
type OperLogModuleItem struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// OperLogTenantActivitiesReq 租户最近操作请求：租户详情里平台对这个租户做过的最近操作。
type OperLogTenantActivitiesReq struct {
	g.Meta   `path:"/tenant-activities" method:"get" tags:"操作日志管理" summary:"获取租户最近操作"`
	TenantId string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// OperLogTenantActivitiesRes 租户最近操作响应，最新的在前，最多 10 条。
type OperLogTenantActivitiesRes struct {
	Items []OperLogTenantActivityItem `json:"items"`
}

// OperLogTenantActivityItem 对租户做过的一次操作：操作对象类型和动作编码、操作人、时间。
type OperLogTenantActivityItem struct {
	Id         int64  `json:"id,string"`
	TargetType string `json:"targetType"`
	Action     string `json:"action"`
	Username   string `json:"username"`
	CreatedAt  string `json:"createdAt"`
}

// OperLogDeleteReq 操作日志删除请求
type OperLogDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"操作日志管理" summary:"删除操作日志"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#monitor.log_delete_ids_required|common.batch_limit"`
}

// OperLogDeleteRes 操作日志删除响应
type OperLogDeleteRes struct{}

// OperLogCleanReq 清空操作日志请求
type OperLogCleanReq struct {
	g.Meta `path:"/clean" method:"post" tags:"操作日志管理" summary:"清空操作日志"`
}

// OperLogCleanRes 清空操作日志响应
type OperLogCleanRes struct{}
