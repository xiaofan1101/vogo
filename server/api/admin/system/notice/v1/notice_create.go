package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"通知中心-发布通知" summary:"新增通知公告"`
	Fields
	Status int `json:"status" d:"2" v:"in:1,2#common.status_invalid" dc:"1 立即发布，2 存为草稿；不传时存为草稿"`
}

// CreateRes 通知公告编辑响应
type CreateRes struct{}
