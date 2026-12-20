package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/templates/update" method:"post" tags:"通知中心" summary:"修改消息模板"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|notification.template_id_invalid"`
}

type UpdateRes struct{}
