package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta `path:"/identity-source/list" method:"get" tags:"身份源" summary:"身份源列表"`
	Query
}

type GetListRes struct {
	Items []SourceItem `json:"items"`
	Total int          `json:"total"`
}
