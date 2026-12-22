package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/notice/delete" method:"post" tags:"会员通知" summary:"删除会员通知"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.notices_required|common.batch_limit"`
}

type DeleteRes struct{}
