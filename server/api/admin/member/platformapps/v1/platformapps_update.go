package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/oauth/platform/apps/update" method:"post" tags:"会员登录配置"`
	Fields
	ID int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes struct {
	ID int64 `json:"id,string"`
}
