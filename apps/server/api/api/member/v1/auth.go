package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AuthOptionsReq struct {
	g.Meta `path:"/member/auth/options" method:"get" tags:"会员认证" summary:"查询当前网站可用登录方式"`
}
type AuthOptionsRes struct {
	Providers       []AuthProvider `json:"providers"`
	SMS             bool           `json:"sms"`
	SMSRegistration bool           `json:"smsRegistration"`
	AllowedPrefixes []string       `json:"allowedPrefixes"`
}

type AuthStartReq struct {
	g.Meta     `path:"/member/oauth/start" method:"post" tags:"会员认证" summary:"发起会员第三方授权"`
	ProviderID int64  `json:"providerId" v:"required|min:1#member.auth_provider_required|member.auth_provider_required"`
	Purpose    string `json:"purpose" v:"required|in:login,bind,reauth#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Action     string `json:"action" v:"max-length:32#member_auth.invalid_auth_request"`
	Scene      string `json:"scene" v:"required|in:web,provider_qr,in_app#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Challenge  string `json:"challenge" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}
type AuthStartRes struct {
	EntryURL  string `json:"entryUrl"`
	FlowID    int64  `json:"flowId,string"`
	ExpiresIn int    `json:"expiresIn"`
}

type AuthEntryReq struct {
	g.Meta `path:"/member/oauth/entry" method:"get" tags:"会员认证" summary:"中央登录域建立浏览器绑定"`
	Ticket string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}
type AuthEntryRes struct{}
type AuthCallbackReq struct {
	g.Meta   `path:"/member/oauth/callback/{provider}/{appRef}" method:"get" tags:"会员认证" summary:"会员第三方授权回调"`
	Provider string `json:"provider" in:"path" v:"required|in:wechat_open,wechat_mp,qq,douyin,alipay,github,google#member_auth.authorization_failed|member_auth.authorization_failed"`
	AppRef   int64  `json:"appRef" in:"path" v:"required|min:1#member_auth.authorization_failed|member_auth.authorization_failed"`
	Code     string `json:"code" v:"max-length:8192#member_auth.authorization_failed"`
	AuthCode string `json:"auth_code" v:"max-length:8192#member_auth.authorization_failed"`
	State    string `json:"state" v:"max-length:100#member_auth.authorization_failed"`
	Entry    string `json:"entry" v:"max-length:43#member_auth.authorization_failed"`
	Error    string `json:"error" v:"max-length:256#member_auth.authorization_failed"`
}
type AuthCallbackRes struct{}
type AuthAppleCallbackReq struct {
	g.Meta `path:"/member/oauth/callback/apple/{appRef}" method:"post" mime:"application/x-www-form-urlencoded" tags:"会员认证" summary:"Apple 表单回调"`
	AppRef int64  `json:"appRef" in:"path" v:"required|min:1#member_auth.authorization_failed|member_auth.authorization_failed"`
	State  string `json:"state" v:"required|length:43,43#member_auth.authorization_failed|member_auth.authorization_failed"`
	Code   string `json:"code" v:"max-length:8192#member_auth.authorization_failed"`
}
type AuthAppleCallbackRes struct{}
type AuthResumeReq struct {
	g.Meta `path:"/member/oauth/resume" method:"get" tags:"会员认证" summary:"Apple 回调恢复浏览器绑定"`
	Ticket string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}
type AuthResumeRes struct{}
type AuthJSAPIReq struct {
	g.Meta `path:"/member/oauth/jsapi/code" method:"post" tags:"会员认证" summary:"支付宝 H5 授权码交换"`
	Entry  string `json:"entry" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Code   string `json:"code" v:"required|max-length:8192#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}
type AuthJSAPIRes struct {
	URL string `json:"url"`
}
type AuthCompleteBody struct {
	Ticket         string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Verifier       string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Confirm        bool   `json:"confirm" dc:"确认首次注册时为 true，表示已勾选同意《用户协议》《隐私政策》"`
	TermsVersion   string `json:"termsVersion" v:"max-length:32#member.terms_version_too_long" dc:"确认注册时必填：页面展示的用户协议版本"`
	PrivacyVersion string `json:"privacyVersion" v:"max-length:32#member.privacy_version_too_long" dc:"确认注册时必填：页面展示的隐私政策版本"`
}
type AuthCompleteReq struct {
	g.Meta `path:"/member/oauth/complete" method:"post" tags:"会员认证" summary:"完成本浏览器的会员授权"`
	AuthCompleteBody
}
type AuthCompleteRes struct {
	Status      string `json:"status"`
	AccessToken string `json:"accessToken,omitempty"`
	TenantID    string `json:"tenantId,omitempty"`
	MemberID    int64  `json:"memberId,string,omitempty"`
	Username    string `json:"username,omitempty"`
	Nickname    string `json:"nickname,omitempty"`
	Grant       string `json:"grant,omitempty"`
	FlowID      int64  `json:"flowId,string,omitempty"`
	Restored    bool   `json:"restored,omitempty" dc:"这次登录恢复了本人注销的账号"`
	MfaTicket   string `json:"mfaTicket,omitempty" dc:"status 为 mfa_required 时返回：会员开启了二次验证，凭它和动态码调用 /member/mfa/verify 完成登录"`
}

type AuthRegisterReq struct {
	g.Meta `path:"/member/oauth/register/confirm" method:"post" tags:"会员认证" summary:"确认首次第三方注册"`
	AuthCompleteBody
}
type AuthRegisterRes = AuthCompleteRes
type AuthSecurityReq struct {
	g.Meta `path:"/member/security" method:"get" tags:"会员认证" summary:"本人可用登录凭据"`
}
type AuthSecurityRes struct {
	HasLocalPassword bool           `json:"hasLocalPassword"`
	PhoneID          int64          `json:"phoneId,string"`
	Phone            string         `json:"phone"`
	Identities       []AuthIdentity `json:"identities"`
}

type AuthReauthReq struct {
	g.Meta   `path:"/member/security/reauth/password" method:"post" tags:"会员认证" summary:"当前会员密码再验证"`
	Password string `json:"password" v:"required|max-length:128#auth.password_empty|auth.password_input_too_long"`
	Action   string `json:"action" v:"required|in:bind,unbind,bind_phone,change_phone,unbind_phone,set_password,change_email,unbind_email,delete_account#member_auth.invalid_auth_request|member_auth.invalid_auth_action"`
}
type AuthGrantRes struct {
	Grant string `json:"grant"`
}
type AuthBindReq struct {
	Verifier string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	g.Meta   `path:"/member/identities/bind/confirm" method:"post" tags:"会员认证" summary:"确认绑定第三方账号"`
	Grant    string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
	NewGrant string `json:"newGrant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
}
type AuthUnbindReq struct {
	g.Meta     `path:"/member/identities/unbind" method:"post" tags:"会员认证" summary:"解绑第三方账号"`
	Grant      string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
	IdentityID int64  `json:"identityId" v:"required|min:1#member.identity_required|member.identity_required"`
}
type AuthSetPasswordReq struct {
	g.Meta   `path:"/member/password/set" method:"post" tags:"会员认证" summary:"无本地密码会员设置密码"`
	Grant    string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
	Password string `json:"password" v:"required|max-length:128#auth.password_empty|auth.password_input_too_long"`
}
type AuthLogoutReq struct {
	g.Meta `path:"/member/logout" method:"post" tags:"会员认证" summary:"退出当前服务端会员会话"`
}
type AuthEmptyRes struct{}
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

type SMSVerifyReq struct {
	g.Meta      `path:"/member/sms/verify" method:"post" tags:"会员认证" summary:"一次性校验短信验证码"`
	ChallengeID int64  `json:"challengeId" v:"required|min:1#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Code        string `json:"code" v:"required|length:6,6#auth.reset_code_required|auth.reset_code_format"`
	Verifier    string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}
type SMSVerifyRes = AuthCompleteRes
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
type PhoneChangeBody struct {
	Grant       string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
	NewGrant    string `json:"newGrant" v:"max-length:43#member_auth.reauthentication_required"`
	ChallengeID int64  `json:"challengeId"`
}
type PhoneBindReq struct {
	g.Meta `path:"/member/phone/bind" method:"post" tags:"会员认证" summary:"绑定已验证登录手机号"`
	PhoneChangeBody
}
type PhoneChangeReq struct {
	g.Meta `path:"/member/phone/change" method:"post" tags:"会员认证" summary:"换绑已验证登录手机号"`
	PhoneChangeBody
}
type PhoneUnbindReq struct {
	g.Meta `path:"/member/phone/unbind" method:"post" tags:"会员认证" summary:"解绑登录手机号"`
	Grant  string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
}
type QRStartReq struct {
	g.Meta              `path:"/member/qr/start" method:"post" tags:"会员认证" summary:"创建电脑扫码登录"`
	ProviderID          int64  `json:"providerId" v:"required|min:1#member.auth_provider_required|member.auth_provider_required"`
	PollChallenge       string `json:"pollChallenge" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	CompletionChallenge string `json:"completionChallenge" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	DeviceHint          string `json:"deviceHint" v:"max-length:200#member_auth.invalid_auth_request"`
}
type QRRes struct {
	ID          int64  `json:"id,string"`
	ScanURL     string `json:"scanUrl,omitempty"`
	DisplayCode string `json:"displayCode,omitempty"`
	Status      string `json:"status"`
	Origin      string `json:"origin,omitempty"`
	DeviceHint  string `json:"deviceHint,omitempty"`
	ExpiresIn   int    `json:"expiresIn"`
}

type QRScanReq struct {
	g.Meta `path:"/member/qr/scan" method:"get" tags:"会员认证" summary:"手机扫码入口"`
	Ticket string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}
type QRMobileStartReq struct {
	g.Meta    `path:"/member/qr/mobile/start" method:"post" tags:"会员认证" summary:"扫码手机发起独立网页授权"`
	Ticket    string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Challenge string `json:"challenge" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}
type QRConfirmReq struct {
	g.Meta `path:"/member/qr/confirm" method:"get" tags:"会员认证" summary:"手机查看目标电脑并确认"`
	Ticket string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}
type QRApproveReq struct {
	Verifier string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	g.Meta   `path:"/member/qr/approve" method:"post" tags:"会员认证" summary:"手机明确批准电脑登录"`
	Ticket   string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Confirm  bool   `json:"confirm"`
}
type QRStatusReq struct {
	g.Meta `path:"/member/qr/status" method:"get" tags:"会员认证" summary:"电脑查询扫码状态"`
	ID     int64 `json:"id" v:"required|min:1#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}
type QRCancelReq struct {
	g.Meta `path:"/member/qr/cancel" method:"post" tags:"会员认证" summary:"取消电脑扫码登录"`
	ID     int64 `json:"id" v:"required|min:1#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
}
type QRCompleteBody struct {
	ID             int64  `json:"id" v:"required|min:1#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Verifier       string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Ticket         string `json:"ticket" v:"max-length:43#member_auth.invalid_auth_request"`
	Confirm        bool   `json:"confirm" dc:"确认首次注册时为 true，表示已勾选同意《用户协议》《隐私政策》"`
	TermsVersion   string `json:"termsVersion" v:"max-length:32#member.terms_version_too_long" dc:"确认注册时必填：页面展示的用户协议版本"`
	PrivacyVersion string `json:"privacyVersion" v:"max-length:32#member.privacy_version_too_long" dc:"确认注册时必填：页面展示的隐私政策版本"`
}
type QRCompleteReq struct {
	g.Meta `path:"/member/qr/complete" method:"post" tags:"会员认证" summary:"原电脑一次性完成扫码登录"`
	QRCompleteBody
}
type QRRegisterReq struct {
	g.Meta `path:"/member/qr/register/confirm" method:"post" tags:"会员认证" summary:"目标电脑确认首次扫码注册"`
	QRCompleteBody
}

type AuthProvider struct {
	ID                int64    `json:"id,string"`
	Provider          string   `json:"provider"`
	Mode              string   `json:"mode"`
	Scenes            []string `json:"scenes"`
	AllowRegistration bool     `json:"allowRegistration"`
	MigrationUntil    string   `json:"migrationUntil,omitempty"`
}

type AuthIdentity struct {
	ID         int64  `json:"id,string"`
	Provider   string `json:"provider"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	ProviderID int64  `json:"providerId,string"`
	Available  bool   `json:"available"`
}
