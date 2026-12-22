package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OptionsReq struct {
	g.Meta  `path:"/options" method:"get" tags:"流程中心" summary:"流程中心的用户、角色、流程定义和部门选择器，一次最多100个"`
	Kind    string `json:"kind" v:"required|in:users,roles,definitions,depts#flow.option_kind_invalid|flow.option_kind_invalid"`
	Purpose string `json:"purpose" v:"in:handle,view#flow.option_purpose_invalid" dc:"只在选用户时有效：handle 只列能办理流程任务的，view 只列能查看流程的；不传列全部有效用户"`
	Keyword string `json:"keyword" v:"max-length:128#flow.option_keyword_too_long"`

	Ids []string `json:"ids" v:"max-length:100|foreach|length:1,19#flow.too_many_targets||flow.target_ids_invalid" dc:"按编号回显已选的，最多 100 个；传了就不看 keyword，已失效的也返回"`
}

type OptionsRes struct {
	Items []Option `json:"items"`
}
