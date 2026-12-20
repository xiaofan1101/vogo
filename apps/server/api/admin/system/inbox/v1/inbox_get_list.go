package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	Keyword     string `json:"keyword" v:"max-length:128#notice.keyword_too_long"`
	SourceKind  string `json:"sourceKind" v:"in:announcement,system,task#notice.source_kind_invalid"`
	CreatedFrom string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo   string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`
	g.Meta      `path:"/inbox" method:"get" tags:"消息中心" summary:"获取当前用户收件箱"`
	Page        int  `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize    int  `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	UnreadOnly  bool `json:"unreadOnly"`
}

type GetListRes struct {
	Items       []Item `json:"items"`
	Total       int    `json:"total"`
	UnreadCount int    `json:"unreadCount"`
}
