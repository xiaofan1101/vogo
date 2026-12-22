package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 定时任务列表请求
type GetListReq struct {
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

// GetListRes 定时任务列表响应
type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
