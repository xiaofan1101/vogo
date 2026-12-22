package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"告警机器人" summary:"修改告警机器人，留空的密钥沿用"`
	Id     int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
	Fields
}

type UpdateRes struct{}
