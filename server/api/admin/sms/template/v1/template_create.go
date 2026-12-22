package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/template/create" method:"post" tags:"通知中心-短信" summary:"新增短信模板"`
	Fields
}

type CreateRes struct {
	Id int64 `json:"id,string"`
}
