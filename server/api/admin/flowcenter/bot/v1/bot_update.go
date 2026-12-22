package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/bot"
)

type UpdateReq struct {
	g.Meta `path:"/bot/update" method:"post" tags:"流程中心" summary:"保存流程机器人；启用后流程提醒同时私信给同一个人"`
	Status int            `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	Config bot.ConfigForm `json:"config" dc:"只用机器人应用，不发群"`
}

type UpdateRes struct{}
