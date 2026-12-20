package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SMSRegisterReq struct {
	g.Meta         `path:"/member/sms/register/confirm" method:"post" tags:"会员认证" summary:"确认首次短信注册"`
	ChallengeID    int64  `json:"challengeId" v:"required|min:1#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Grant          string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
	Verifier       string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Confirm        bool   `json:"confirm" dc:"为 true 表示已勾选同意《用户协议》《隐私政策》"`
	TermsVersion   string `json:"termsVersion" v:"max-length:32#member.terms_version_too_long" dc:"页面展示的用户协议版本"`
	PrivacyVersion string `json:"privacyVersion" v:"max-length:32#member.privacy_version_too_long" dc:"页面展示的隐私政策版本"`
}

type SMSRegisterRes = AuthCompleteRes
