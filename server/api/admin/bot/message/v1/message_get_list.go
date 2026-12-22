package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta      `path:"/list" method:"get" tags:"机器人" summary:"分页查询机器人发送队列记录"`
	Page        int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize    int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Platform    string `json:"platform" v:"in:feishu,lark,wecom,dingtalk,telegram#bot.platform_unsupported"`
	Status      string `json:"status" v:"in:queued,sending,sent,failed,cancelled#bot.message_status_invalid"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo   string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	ExactTotal  bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒）"`
}

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	TotalCapped bool   `json:"totalCapped" dc:"总数超过 10000 条时为 true"`
}
