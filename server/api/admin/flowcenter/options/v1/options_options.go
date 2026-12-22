package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OptionsReq struct {
	g.Meta  `path:"/options" method:"get" tags:"流程中心" summary:"分页上限100的流程用户或角色选择器"`
	Kind    string `json:"kind" v:"in:users,roles#flow.option_kind_invalid"`
	Keyword string `json:"keyword" v:"max-length:128#flow.option_keyword_too_long"`

	Ids []string `json:"ids" v:"max-length:100|foreach|length:1,19#flow.too_many_targets||flow.target_ids_invalid" dc:"按编号回显已选的用户或角色，最多 100 个；传了就不看 keyword，已失效的也返回"`
}

type OptionsRes struct {
	Items []Option `json:"items"`
}
