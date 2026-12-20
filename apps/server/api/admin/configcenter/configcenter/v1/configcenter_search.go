package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SearchReq struct {
	g.Meta   `path:"/search" method:"get" tags:"配置中心" summary:"跨命名空间搜索配置"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:200#common.page_size_too_small|common.page_size_max_200"`
	Keyword  string `json:"keyword" v:"required|max-length:100#config_center.search_keyword_required|common.keyword_too_long"`
	AppId    int64  `json:"appId"`
}

type SearchRes struct {
	Items []SearchItem `json:"items"`
	Total int          `json:"total"`
}
