package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta `path:"/menu/status" method:"post" tags:"会员菜单" summary:"修改会员菜单状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#member.menus_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type StatusRes struct{}
