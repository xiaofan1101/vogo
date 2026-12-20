package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"通知中心-发布通知" summary:"新增通知公告"`
	Fields
}

// CreateRes 通知公告编辑响应
type CreateRes struct{}
