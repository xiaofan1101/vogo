package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CancelBindReq struct {
	g.Meta `path:"/cancel-bind" method:"post" transaction:"service" tags:"机器人" summary:"取消自己发起的绑定"`
	ID     string `json:"id" v:"required|max-length:32#bot.bind_invalid|bot.bind_invalid"`
}

type CancelBindRes struct{}
