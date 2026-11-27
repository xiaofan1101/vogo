package monitor

import "github.com/gogf/gf/v2/frame/g"

// CronListReq 定时任务列表请求
type CronListReq struct {
	Filters      string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	InvokeTarget string `json:"invokeTarget" v:"max-length:200"`
	CreatedFrom  string `json:"createdFrom" v:"max-length:40"`
	CreatedTo    string `json:"createdTo" v:"max-length:40"`
	g.Meta       `path:"/list" method:"get" tags:"定时任务管理" summary:"获取定时任务列表"`
	Page         int    `json:"page" d:"1" v:"min:1"`
	PageSize     int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Name         string `json:"name" v:"max-length:128#任务名称最长 128 个字符"`
	GroupName    string `json:"groupName" v:"max-length:64#任务分组最长 64 个字符"`
	Status       int    `json:"status"`
}

// CronListRes 定时任务列表响应
type CronListRes struct {
	Items []CronItem `json:"items"`
	Total int        `json:"total"`
}

// CronItem 定时任务项
type CronItem struct {
	AuditInfo
	Id             int64  `json:"id,string"`
	Name           string `json:"name"`
	GroupName      string `json:"groupName"`
	InvokeTarget   string `json:"invokeTarget"`
	CronExpression string `json:"cronExpression"`
	MisfirePolicy  int    `json:"misfirePolicy"`
	Concurrent     bool   `json:"concurrent"`
	Status         int    `json:"status"`
	Sort           int    `json:"sort"`
	Remark         string `json:"remark"`
	// NextTriggerAt 是下一次计划执行时间，停用或没有计划时为空。
	NextTriggerAt string `json:"nextTriggerAt"`
	// LastRunStatus 是最近一次执行的状态，从未执行时为 null；状态值与执行日志一致。
	LastRunStatus *int   `json:"lastRunStatus"`
	LastRunAt     string `json:"lastRunAt"`
	LastRunError  string `json:"lastRunError"`
}

// CronHandlersReq 可以作为调用目标的已注册处理器
type CronHandlersReq struct {
	g.Meta `path:"/handlers" method:"get" tags:"定时任务管理" summary:"获取可选的调用目标"`
}

// CronHandlersRes 已注册处理器名称
type CronHandlersRes struct {
	Items []string `json:"items"`
}

// CronPreviewReq 预览 Cron 表达式接下来的触发时间
type CronPreviewReq struct {
	g.Meta     `path:"/preview" method:"get" tags:"定时任务管理" summary:"预览触发时间"`
	Expression string `json:"expression" v:"required|max-length:64#Cron表达式不能为空|Cron表达式最长 64 个字符"`
}

// CronPreviewRes 接下来的触发时间
type CronPreviewRes struct {
	Valid bool     `json:"valid"`
	Times []string `json:"times"`
}

// CronEditReq 定时任务编辑请求（创建/更新）
type CronEditReq struct {
	g.Meta         `path:"/edit" method:"post" tags:"定时任务管理" summary:"创建或更新定时任务"`
	Id             int64  `json:"id"`
	Name           string `json:"name" v:"required|max-length:128#任务名称不能为空|任务名称最长 128 个字符"`
	GroupName      string `json:"groupName" d:"default" v:"max-length:64#任务分组最长 64 个字符"`
	InvokeTarget   string `json:"invokeTarget" v:"required|max-length:512#调用目标不能为空|调用目标最长 512 个字符"`
	CronExpression string `json:"cronExpression" v:"required|max-length:64#Cron表达式不能为空|Cron表达式最长 64 个字符"`
	MisfirePolicy  int    `json:"misfirePolicy" d:"1" v:"in:0,1"`
	Concurrent     bool   `json:"concurrent"`
	Status         int    `json:"status" d:"1" v:"in:1,2#状态值无效"`
	Sort           int    `json:"sort" d:"0"`
	Remark         string `json:"remark" v:"max-length:500#备注最长 500 个字符"`
}

// CronEditRes 定时任务编辑响应
type CronEditRes struct{}

// CronDeleteReq 定时任务删除请求
type CronDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"定时任务管理" summary:"删除定时任务"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的定时任务|单次批量操作最多支持100项"`
}

// CronDeleteRes 定时任务删除响应
type CronDeleteRes struct{}

// CronStatusReq 定时任务状态修改请求
type CronStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"定时任务管理" summary:"修改定时任务状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择定时任务|单次批量操作最多支持100项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// CronStatusRes 定时任务状态修改响应
type CronStatusRes struct{}

type CronRunReq struct {
	RequestId string `json:"requestId" v:"required|max-length:80"`
	g.Meta    `path:"/run" method:"post" tags:"定时任务管理" summary:"立即执行定时任务" transaction:"service"`
	Id        int64 `json:"id" v:"required#任务ID不能为空"`
}

type CronRunRes struct{}

type CronLogListReq struct {
	TaskId       int64 `json:"taskId" v:"min:0"`
	g.Meta       `path:"/log/list" method:"get" tags:"定时任务管理" summary:"获取定时任务日志"`
	Page         int    `json:"page" d:"1" v:"min:1"`
	PageSize     int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Status       int    `json:"status" d:"-1"`
	TaskName     string `json:"taskName" v:"max-length:128#任务名称最长 128 个字符"`
	InvokeTarget string `json:"invokeTarget" v:"max-length:512#调用目标最长 512 个字符"`
}

type CronLogListRes struct {
	Items []CronLogItem `json:"items"`
	Total int           `json:"total"`
}

type CronLogItem struct {
	TaskId       int64  `json:"taskId,string"`
	TriggerKind  string `json:"triggerKind"`
	CreatedAt    string `json:"createdAt"`
	Id           int64  `json:"id,string"`
	TenantId     string `json:"tenantId"`
	TaskName     string `json:"taskName"`
	InvokeTarget string `json:"invokeTarget"`
	Status       int    `json:"status"`
	Error        string `json:"error"`
	Duration     int    `json:"duration"`
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt"`
	RetryOf      int64  `json:"retryOf,string"`
	// ConfirmedBy 为 0 表示未人工确认；ConfirmRemark 是人工确认时的核对说明。
	ConfirmedBy   int64  `json:"confirmedBy,string"`
	ConfirmedAt   string `json:"confirmedAt"`
	ConfirmRemark string `json:"confirmRemark"`
}

// CronLogConfirmReq 人工确认结果未知的执行
type CronLogConfirmReq struct {
	g.Meta `path:"/log/confirm" method:"post" tags:"定时任务管理" summary:"人工确认结果未知的执行"`
	Id     int64  `json:"id" v:"required#日志ID不能为空"`
	Result string `json:"result" v:"required|in:succeeded,failed#请选择核对结果|核对结果无效"`
	Remark string `json:"remark" v:"required|max-length:255#请填写核对说明|核对说明不能超过255个字符"`
}

// CronLogConfirmRes 人工确认结果响应
type CronLogConfirmRes struct{}

type CronLogDetailReq struct {
	g.Meta `path:"/log/detail" method:"get" tags:"定时任务管理" summary:"获取定时任务日志详情"`
	Id     int64 `json:"id" v:"required#日志ID不能为空"`
}

type CronLogDetailRes struct {
	Item CronLogItem `json:"item"`
}

type CronLogRetryReq struct {
	g.Meta `path:"/log/retry" method:"post" tags:"定时任务管理" summary:"重试失败的定时任务" transaction:"service"`
	Id     int64 `json:"id" v:"required#日志ID不能为空"`
}

type CronLogRetryRes struct{}

type CronLogClearReq struct {
	g.Meta `path:"/log/clear" method:"post" tags:"定时任务管理" summary:"清理定时任务日志"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择要删除的任务日志|单次批量操作最多支持100项"`
}

type CronLogClearRes struct{}
