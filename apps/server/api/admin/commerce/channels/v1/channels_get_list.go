package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 支付渠道列表请求
type GetListReq struct {
	g.Meta `path:"/payment/channel-list" method:"get" tags:"商业化" summary:"获取启用支付渠道列表"`
}

// GetListRes 支付渠道列表响应
type GetListRes struct {
	Items []ChannelItem `json:"items"`
}
