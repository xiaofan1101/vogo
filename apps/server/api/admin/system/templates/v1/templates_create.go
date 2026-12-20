package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/templates/create" method:"post" tags:"通知中心" summary:"新增消息模板"`
	Fields
}

type CreateRes struct{}
