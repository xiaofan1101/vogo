package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PortalMemberRegisterReq struct {
	g.Meta   `path:"/member/register" method:"post" tags:"官网会员" summary:"官网会员注册"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Username string `json:"username" v:"required|max-length:100#member.account_required|member.account_too_long"`
	Password string `json:"password" v:"required|max-length:128#auth.password_empty|auth.password_input_too_long"`
	Nickname string `json:"nickname" v:"max-length:100#member.nickname_too_long"`
	RealName string `json:"realName" v:"max-length:100#member.name_too_long"`
	Birthday string `json:"birthday" v:"max-length:10#member.birthday_format_invalid"`
	// 注册必须勾选同意《用户协议》《隐私政策》，并带上页面展示的两个版本；版本不是当前版本时拒绝。
	Agreed         bool   `json:"agreed" dc:"已勾选同意《用户协议》《隐私政策》"`
	TermsVersion   string `json:"termsVersion" v:"max-length:32#member.terms_version_too_long" dc:"页面展示的用户协议版本"`
	PrivacyVersion string `json:"privacyVersion" v:"max-length:32#member.privacy_version_too_long" dc:"页面展示的隐私政策版本"`
}

type PortalMemberRegisterRes struct{}
