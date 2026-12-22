package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/bot"
)

type GroupsReq struct {
	g.Meta `path:"/groups" method:"post" transaction:"service" tags:"机器人" summary:"列出飞书、Lark 机器人应用所在的群"`
	Target
}

type GroupsRes struct {
	Items []bot.Group `json:"items"`
}
