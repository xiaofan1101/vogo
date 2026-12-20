package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/menu/delete" method:"post" tags:"会员菜单" summary:"删除会员菜单"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.menus_required|common.batch_limit"`
}

type DeleteRes struct{}
