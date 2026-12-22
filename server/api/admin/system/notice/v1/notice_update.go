package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"通知中心-发布通知" summary:"修改通知公告"`
	Fields
	Id     int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
	Status int   `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

// UpdateRes 通知公告编辑响应
type UpdateRes struct{}
