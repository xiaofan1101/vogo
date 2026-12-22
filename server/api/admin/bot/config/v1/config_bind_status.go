package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/bot"
)

type BindStatusReq struct {
	g.Meta `path:"/bind-status" method:"get" transaction:"service" tags:"机器人" summary:"查询自己发起的绑定的进度"`
	ID     string `json:"id" v:"required|max-length:32#bot.bind_invalid|bot.bind_invalid"`
}

type BindStatusRes struct {
	Status string    `json:"status" dc:"connecting 连接中，waiting 等群里发数字，found 已找到群，failed 连接失败，expired 已过期或取消"`
	Group  bot.Group `json:"group"`
	Sender string    `json:"sender" dc:"在群里发数字的人"`
	Reason string    `json:"reason"`
}
