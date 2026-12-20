package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StatusReq struct {
	g.Meta `path:"/notice/status" method:"post" tags:"会员通知" summary:"修改会员通知状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit" dc:"启用仅限单条，停用可批量操作"`
	Status int     `json:"status" v:"in:1,2#common.status_invalid"`
}

type StatusRes struct{}
