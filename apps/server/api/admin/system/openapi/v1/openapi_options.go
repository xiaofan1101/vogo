package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OptionsReq struct {
	g.Meta   `path:"/options" method:"get" tags:"API 管理" summary:"搜索本租户的开发者和可绑定的业务范围，每次最多 100 项"`
	Kind     string `json:"kind" v:"required|in:developer,app,environment,namespace,job#openapi.option_kind_invalid|openapi.option_kind_invalid"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	ParentId int64  `json:"parentId" v:"min:0#openapi.parent_id_invalid"`
}

type OptionsRes struct {
	Items []Option `json:"items"`
}
