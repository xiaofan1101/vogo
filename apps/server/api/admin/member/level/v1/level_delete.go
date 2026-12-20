package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/level/delete" method:"post" tags:"会员等级" summary:"删除会员等级"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.delete_levels_required|common.batch_limit"`
}

type DeleteRes struct{}
