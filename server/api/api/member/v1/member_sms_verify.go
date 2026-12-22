package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SMSVerifyReq struct {
	g.Meta      `path:"/member/sms/verify" method:"post" tags:"会员认证" summary:"一次性校验短信验证码"`
	ChallengeID int64  `json:"challengeId" v:"required|min:1#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Code        string `json:"code" v:"required|length:6,6#auth.reset_code_required|auth.reset_code_format"`
	Verifier    string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}

type SMSVerifyRes = AuthCompleteRes
