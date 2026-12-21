package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OptionsReq struct {
	g.Meta  `path:"/options" method:"get" tags:"API 管理" summary:"搜索本租户的开发者和可绑定的任务，每次最多 100 项"`
	Kind    string `json:"kind" v:"required|in:developer,job#openapi.option_kind_invalid|openapi.option_kind_invalid"`
	Keyword string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
}

type OptionsRes struct {
	Items []Option `json:"items"`
}
