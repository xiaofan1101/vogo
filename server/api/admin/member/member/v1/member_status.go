package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 会员状态请求。
type StatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"会员管理" summary:"修改会员状态" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.member_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type StatusRes struct{}
