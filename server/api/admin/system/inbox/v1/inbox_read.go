package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ReadReq struct {
	g.Meta `path:"/inbox/read" method:"post" tags:"消息中心" summary:"标记消息已读"`
	Id     int64 `json:"id" v:"required#notice.message_id_required"`
}

type ReadRes struct{}
