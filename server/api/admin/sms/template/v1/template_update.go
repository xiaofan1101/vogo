package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/template/update" method:"post" tags:"通知中心-短信" summary:"修改短信模板"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|sms.template_id_invalid"`
}

type UpdateRes struct {
	Id int64 `json:"id,string"`
}
