package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/oauth/platform/apps/create" method:"post" tags:"会员登录配置"`
	Fields
}

type CreateRes struct {
	ID int64 `json:"id,string"`
}
