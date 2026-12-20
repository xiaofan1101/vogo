package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// Simulation never performs network I/O or writes a delivery record.
type SimulateReq struct {
	g.Meta  `path:"/channels/simulate" method:"post" tags:"通知中心" summary:"模拟通知协议和回执，不对外发送"`
	Channel string `json:"channel" v:"required|in:inbox,email,sms,telegram,lark,wecom,dingtalk,webhook#notification.channel_required|notification.channel_unsupported"`
	Title   string `json:"title" v:"required|max-length:128#notification.title_required|notification.title_too_long"`
	Content string `json:"content" v:"required|max-length:20000#notification.content_required|notification.content_max"`
	Outcome string `json:"outcome" v:"required|in:accepted,rejected,timeout#notification.outcome_required|notification.outcome_invalid"`
}

type SimulateRes struct {
	Mode    string `json:"mode"`
	Status  string `json:"status"`
	Request string `json:"request"`
}
