package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SMSSendReq struct {
	g.Meta    `path:"/member/sms/send" method:"post" tags:"会员认证" summary:"发送会员认证短信"`
	Phone     string `json:"phone" v:"required|max-length:32#member.phone_required|member.phone_too_long"`
	Purpose   string `json:"purpose" v:"required|in:login,bind_phone,change_phone,reauth#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Action    string `json:"action" v:"max-length:32#member_auth.invalid_auth_request"`
	RequestID string `json:"requestId" v:"required|length:16,64#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Challenge string `json:"challenge" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type SMSSendRes struct {
	ChallengeID    int64  `json:"challengeId,string"`
	DeliveryStatus string `json:"deliveryStatus"`
	RetryAfter     int    `json:"retryAfter"`
	ExpiresIn      int    `json:"expiresIn"`
}
