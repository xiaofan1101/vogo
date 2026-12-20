package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OptionsReq struct {
	g.Meta  `path:"/options" method:"get" tags:"流程中心" summary:"分页上限100的流程用户或角色选择器"`
	Kind    string `json:"kind" v:"in:users,roles#flow.option_kind_invalid"`
	Keyword string `json:"keyword" v:"max-length:128#flow.option_keyword_too_long"`
}

type OptionsRes struct {
	Items []Option `json:"items"`
}
