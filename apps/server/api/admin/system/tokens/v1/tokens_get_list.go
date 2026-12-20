package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta   `path:"/tokens" method:"get" tags:"API 管理" summary:"分页查询 API Token；不返回摘要或明文"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100#openapi.page_size_invalid"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
