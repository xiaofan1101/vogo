package system

import "github.com/gogf/gf/v2/frame/g"

type ExportTaskPreviewReq struct {
	g.Meta     `path:"/preview" method:"post" tags:"导出任务" summary:"预检导出权限和数据量"`
	ExportType string         `json:"exportType" v:"required|in:user,member,oper_log,login_log,tenant,tenant_package,order,payment,refund,invoice,contract,balance_log,points_log,checkin,member_login_log,member_group,member_level,member_notice,sms_log,cron_log,alert_incident,role,post,dict_type,dict_data,article,document,notice,attachment,release,job,execution,alert_event,delivery,employee#export.type_required|export.type_unsupported"`
	Query      map[string]any `json:"query" v:"max-length:20#export.query_too_many"`
}

type ExportTaskPreviewRes struct {
	Total           int  `json:"total"`
	ConfirmRequired bool `json:"confirmRequired"`
}

type ExportTaskCreateReq struct {
	g.Meta     `path:"/create" method:"post" tags:"导出任务" summary:"创建异步导出任务"`
	ExportType string         `json:"exportType" v:"required|in:user,member,oper_log,login_log,tenant,tenant_package,order,payment,refund,invoice,contract,balance_log,points_log,checkin,member_login_log,member_group,member_level,member_notice,sms_log,cron_log,alert_incident,role,post,dict_type,dict_data,article,document,notice,attachment,release,job,execution,alert_event,delivery,employee#export.type_required|export.type_unsupported"`
	Query      map[string]any `json:"query" v:"max-length:20#export.query_too_many"`
	Confirmed  bool           `json:"confirmed" dc:"超过一万条时已确认导出"`
}

type ExportTaskCreateRes struct {
	Id int64 `json:"id,string"`
}

type ExportTaskListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"导出任务" summary:"获取异步导出任务列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	ExportType    string `json:"exportType" v:"max-length:64#export.type_too_long"`
	Status        string `json:"status" v:"max-length:16#export.status_too_long"`
	// All 为 true 时列出全部用户的导出任务，需要 system:export:audit 权限。
	All        bool `json:"all"`
	ExactTotal bool `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type ExportTaskItem struct {
	Id         int64          `json:"id,string"`
	ExportType string         `json:"exportType"`
	Query      map[string]any `json:"query"`
	Status     string         `json:"status"`
	Progress   int            `json:"progress"`
	RowCount   int            `json:"rowCount"`
	FileName   string         `json:"fileName"`
	FileSize   int64          `json:"fileSize"`
	Error      string         `json:"error"`
	ExpiresAt  string         `json:"expiresAt"`
	StartedAt  string         `json:"startedAt"`
	FinishedAt string         `json:"finishedAt"`
	CreatedBy  int64          `json:"createdBy,string"`
	// CreatedByName 是提交人，审计视图下用于区分不同用户的任务。
	CreatedByName string `json:"createdByName"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

type ExportTaskListRes struct {
	Items       []ExportTaskItem `json:"items"`
	Total       int              `json:"total"`
	TotalCapped bool             `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

type ExportTaskDetailReq struct {
	g.Meta `path:"/detail" method:"get" tags:"导出任务" summary:"获取异步导出任务详情"`
	Id     int64 `json:"id" v:"required#export.task_id_required"`
}

type ExportTaskDetailRes struct {
	Item ExportTaskItem `json:"item"`
}

type ExportTaskCancelReq struct {
	g.Meta `path:"/cancel" method:"post" tags:"导出任务" summary:"取消异步导出任务"`

	Ids         []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	PendingOnly bool    `json:"pendingOnly" dc:"仅取消排队中的任务，多条时强制开启"`
}

type ExportTaskCancelRes struct{}

type ExportTaskRetryReq struct {
	g.Meta `path:"/retry" method:"post" tags:"导出任务" summary:"重试异步导出任务"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type ExportTaskRetryRes struct{}

type ExportTaskDownloadReq struct {
	g.Meta `path:"/download" method:"get" tags:"导出任务" summary:"下载异步导出文件" transaction:"service"`
	Id     int64 `json:"id" v:"required#export.task_id_required"`
}

type ExportTaskDownloadRes struct{}
