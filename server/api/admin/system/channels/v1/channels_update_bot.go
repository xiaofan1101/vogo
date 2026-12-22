package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"vogo/api/admin/bot"
)

type UpdateBotReq struct {
	g.Meta `path:"/channels/update-bot" method:"post" tags:"通知中心" summary:"保存企业聊天软件渠道；群机器人地址和机器人应用都启用就都发"`
	Status int            `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	Config bot.ConfigForm `json:"config"`
}

type UpdateBotRes struct{}
