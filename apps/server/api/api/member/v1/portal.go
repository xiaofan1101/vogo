package v1

import "github.com/gogf/gf/v2/frame/g"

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

type PortalMemberLoginReq struct {
	g.Meta   `path:"/member/login" method:"post" tags:"官网会员" summary:"官网会员登录"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Username string `json:"username" v:"required|max-length:100#member.account_required|member.account_too_long"`
	Password string `json:"password" v:"required|max-length:128#auth.password_empty|auth.password_input_too_long"`
	// 同一账号或同一 IP 失败较多后必须提交图形验证码，否则返回 captcha_required。
	CaptchaId     string `json:"captchaId" v:"max-length:64#captcha.id_invalid" dc:"图形验证码 ID（GET /api/v1/captcha 返回）"`
	CaptchaAnswer string `json:"captchaAnswer" v:"max-length:16#captcha.answer_too_long" dc:"图形验证码答案，不区分大小写"`
}

type PortalMemberLoginRes struct {
	AccessToken string `json:"accessToken"`
	TenantId    string `json:"tenantId"`
	MemberId    int64  `json:"memberId,string"`
	UserId      string `json:"userId"`
	Username    string `json:"username"`
	Nickname    string `json:"nickname"`
	Restored    bool   `json:"restored" dc:"这次登录恢复了本人注销的账号"`
	MfaRequired bool   `json:"mfaRequired" dc:"密码正确但会员开启了二次验证：没有签发令牌，凭 mfaTicket 和动态码调用 /member/mfa/verify 完成登录"`
	MfaTicket   string `json:"mfaTicket,omitempty" dc:"二次验证票据，5 分钟内有效"`
}

type PortalMemberProfileReq struct {
	g.Meta `path:"/member/profile" method:"get" tags:"官网会员" summary:"获取官网会员资料"`
}

type PortalMemberProfileRes struct {
	MustChangePassword bool   `json:"mustChangePassword"`
	MfaSetupRequired   bool   `json:"mfaSetupRequired"`
	Id                 int64  `json:"id,string"`
	TenantId           string `json:"tenantId"`
	UserId             string `json:"userId"`
	Username           string `json:"username"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	EmailVerified      bool   `json:"emailVerified" dc:"邮箱是否已在会员中心用验证码验证；找回密码只发到已验证的邮箱"`
	// EmailChangeAvailable 为 false 时平台邮件服务未配置，会员中心的更换邮箱入口置灰并说明原因。
	EmailChangeAvailable bool   `json:"emailChangeAvailable" dc:"平台邮件服务可用，可以在会员中心更换邮箱"`
	Nickname             string `json:"nickname"`
	RealName             string `json:"realName"`
	AvatarAttachmentId   int64  `json:"avatarAttachmentId,string"`
	AvatarUrl            string `json:"avatarUrl"`
	Gender               int    `json:"gender"`
	Birthday             string `json:"birthday"`
	LevelId              int64  `json:"levelId,string"`
	GroupId              int64  `json:"groupId,string"`
	Points               int64  `json:"points"`
	Balance              int64  `json:"balance"`
	Status               int    `json:"status"`
	RegisterAt           string `json:"registerAt"`
	RegisterIp           string `json:"registerIp"`
	// DeletedRetentionYears 是注销后账号保留的年数：期间用原来的登录方式重新登录即恢复，满期后清除个人数据。
	DeletedRetentionYears int `json:"deletedRetentionYears" dc:"注销后账号保留的年数"`
	// TenantInMaintenance 为 true 时租户在维护中，会员只能查看、不能修改，页面顶部显示提示条。
	TenantInMaintenance bool `json:"tenantInMaintenance" dc:"租户维护中：只能查看、不能修改"`
}
