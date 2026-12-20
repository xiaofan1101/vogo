package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 操作日志列表请求
type GetListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"操作日志管理" summary:"获取操作日志列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Module        string `json:"module" v:"max-length:64#monitor.oper_module_invalid" dc:"模块编码，取值见模块列表接口；空表示不限"`
	Target        string `json:"target" v:"max-length:128#monitor.oper_target_too_long" dc:"操作对象编号，按变更涉及的对象精确匹配"`
	Username      string `json:"username" v:"max-length:64#auth.username_too_long"`
	Status        int    `json:"status" v:"in:0,1,2,3#common.status_invalid" dc:"0不限，1成功，2失败，3结果待确认"`
	BeginTime     string `json:"beginTime" v:"max-length:40#common.created_from_invalid"`
	EndTime       string `json:"endTime" v:"max-length:40#common.created_to_invalid"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

// GetListRes 操作日志列表响应
type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
