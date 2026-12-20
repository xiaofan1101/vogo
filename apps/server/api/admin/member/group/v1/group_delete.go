package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/group/delete" method:"post" tags:"会员分组" summary:"删除会员分组"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.groups_required|common.batch_limit"`
}

type DeleteRes struct{}
