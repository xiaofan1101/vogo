package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	g.Meta `path:"/inbox/detail" method:"get" tags:"消息中心" summary:"查询当前用户通知详情"`
	Id     int64 `json:"id" v:"required|min:1#notice.message_id_required|notice.message_id_required"`
}

type GetOneRes struct {
	Item Item `json:"item"`
}
