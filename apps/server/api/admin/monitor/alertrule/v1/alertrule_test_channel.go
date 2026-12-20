package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type TestChannelReq struct {
	g.Meta   `path:"/alert-rules/test-channel" method:"post" tags:"系统告警" summary:"测试告警通知渠道"`
	Channel  string `json:"channel" v:"required|in:inbox,email,webhook#monitor.channel_empty|monitor.channel_unsupported"`
	Receiver string `json:"receiver" v:"required|max-length:2048#monitor.receiver_required|monitor.receiver_too_long"`
}

type TestChannelRes struct {
	ReceiverMasked string `json:"receiverMasked"`
}
