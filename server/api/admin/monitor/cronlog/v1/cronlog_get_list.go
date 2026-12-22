package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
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

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
