package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/notice/create" method:"post" tags:"会员通知" summary:"新增会员通知"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
