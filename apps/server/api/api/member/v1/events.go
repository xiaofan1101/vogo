package v1

import "github.com/gogf/gf/v2/frame/g"

type AppleNotificationReq struct {
	g.Meta  `path:"/member/oauth/events/apple/{appRef}/{scope}" method:"post" tags:"会员认证" summary:"Apple 签名账户通知"`
	AppRef  int64  `json:"appRef" in:"path" v:"required|min:1#member_auth.invalid_provider_event|member_auth.invalid_provider_event"`
	Scope   string `json:"scope" in:"path" v:"required|max-length:32#member_auth.invalid_provider_event|member_auth.invalid_provider_event"`
	Payload string `json:"payload" v:"required|max-length:32768#member_auth.invalid_provider_event|member_auth.invalid_provider_event"`
}
type AlipayNotificationReq struct {
	g.Meta `path:"/member/oauth/events/alipay/{appRef}/{scope}" method:"post" mime:"application/x-www-form-urlencoded" tags:"会员认证" summary:"支付宝签名授权取消通知"`
	AppRef int64  `json:"appRef" in:"path" v:"required|min:1#member_auth.invalid_provider_event|member_auth.invalid_provider_event"`
	Scope  string `json:"scope" in:"path" v:"required|max-length:32#member_auth.invalid_provider_event|member_auth.invalid_provider_event"`
}
