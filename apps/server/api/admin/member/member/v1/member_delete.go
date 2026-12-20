package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 会员删除请求。
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"会员管理" summary:"删除会员" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.delete_members_required|common.batch_limit"`
}

type DeleteRes struct{}
