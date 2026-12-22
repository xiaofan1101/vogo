package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta `path:"/level/status" method:"post" tags:"会员等级" summary:"修改会员等级状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.levels_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type StatusRes struct{}
