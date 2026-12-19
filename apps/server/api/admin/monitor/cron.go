package monitor

import "github.com/gogf/gf/v2/frame/g"

// CronListReq 定时任务列表请求
type CronListReq struct {
	Filters      string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	InvokeTarget string `json:"invokeTarget" v:"max-length:200#cron.invoke_target_filter_too_long"`
	CreatedFrom  string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo    string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta       `path:"/list" method:"get" tags:"定时任务管理" summary:"获取定时任务列表"`
	Page         int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize     int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Name         string `json:"name" v:"max-length:128#cron.name_too_long"`
	GroupName    string `json:"groupName" v:"max-length:64#cron.group_too_long"`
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
	Expression string `json:"expression" v:"required|max-length:64#cron.expression_required|cron.expression_too_long"`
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
	Name           string `json:"name" v:"required|max-length:128#cron.name_required|cron.name_too_long"`
	GroupName      string `json:"groupName" d:"default" v:"max-length:64#cron.group_too_long"`
	InvokeTarget   string `json:"invokeTarget" v:"required|max-length:512#cron.invoke_target_required|cron.invoke_target_too_long"`
	CronExpression string `json:"cronExpression" v:"required|max-length:64#cron.expression_required|cron.expression_too_long"`
	MisfirePolicy  int    `json:"misfirePolicy" d:"1" v:"in:0,1#cron.misfire_policy_invalid"`
	Concurrent     bool   `json:"concurrent"`
	Status         int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark         string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// CronEditRes 定时任务编辑响应
type CronEditRes struct{}

// CronDeleteReq 定时任务删除请求
type CronDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"定时任务管理" summary:"删除定时任务"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#cron.delete_ids_required|common.batch_limit"`
}

// CronDeleteRes 定时任务删除响应
type CronDeleteRes struct{}

// CronStatusReq 定时任务状态修改请求
type CronStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"定时任务管理" summary:"修改定时任务状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#cron.ids_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// CronStatusRes 定时任务状态修改响应
type CronStatusRes struct{}

type CronRunReq struct {
	RequestId string `json:"requestId" v:"required|max-length:80#cron.request_id_required|cron.request_id_invalid"`
	g.Meta    `path:"/run" method:"post" tags:"定时任务管理" summary:"立即执行定时任务" transaction:"service"`
	Id        int64 `json:"id" v:"required#cron.task_id_required"`
}

type CronRunRes struct{}

type CronLogListReq struct {
	TaskId        int64  `json:"taskId" v:"min:0#cron.task_id_invalid"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	g.Meta        `path:"/log/list" method:"get" tags:"定时任务管理" summary:"获取定时任务日志"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Status        int    `json:"status" d:"-1"`
	TaskName      string `json:"taskName" v:"max-length:128#cron.name_too_long"`
	InvokeTarget  string `json:"invokeTarget" v:"max-length:512#cron.invoke_target_too_long"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type CronLogListRes struct {
	Items       []CronLogItem `json:"items"`
	Total       int           `json:"total"`
	TotalCapped bool          `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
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

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`

	Result string `json:"result" v:"required|in:succeeded,failed#cron.confirm_result_required|cron.confirm_result_invalid"`
	Remark string `json:"remark" v:"required|max-length:255#cron.confirm_remark_required|cron.confirm_remark_too_long"`
}

// CronLogConfirmRes 人工确认结果响应
type CronLogConfirmRes struct{}

type CronLogDetailReq struct {
	g.Meta `path:"/log/detail" method:"get" tags:"定时任务管理" summary:"获取定时任务日志详情"`
	Id     int64 `json:"id" v:"required#cron.log_id_required"`
}

type CronLogDetailRes struct {
	Item CronLogItem `json:"item"`
}

type CronLogRetryReq struct {
	g.Meta `path:"/log/retry" method:"post" tags:"定时任务管理" summary:"重试失败的定时任务" transaction:"service"`
	Id     int64 `json:"id" v:"required#cron.log_id_required"`
}

type CronLogRetryRes struct{}
