package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"业务队列" summary:"获取业务队列明细"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Queue    string `json:"queue" v:"required|in:attachment_delete,export_task,monitor_alert_delivery#queue.name_required|queue.name_invalid"`
	Status   string `json:"status" v:"max-length:16#queue.status_too_long"`
	// Keyword 匹配对象编号或名称；错误信息不参与搜索
	Keyword string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
