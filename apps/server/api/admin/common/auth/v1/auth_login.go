package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// LoginReq 登录请求
type LoginReq struct {
	g.Meta   `path:"/login" method:"post" tags:"认证" summary:"用户登录"`
	Username string `json:"username" v:"required|max-length:64#auth.username_empty|auth.username_too_long"`
	Password string `json:"password" v:"required|max-length:128#auth.password_empty|auth.password_input_too_long"`
	TenantId string `json:"tenantId" d:"default" v:"max-length:32#auth.tenant_id_too_long"`
	// 同一账号或同一 IP 失败较多后必须提交图形验证码，否则返回 captcha_required。
	CaptchaId     string `json:"captchaId" v:"max-length:64#captcha.id_invalid" dc:"图形验证码 ID（GET /api/v1/captcha 返回）"`
	CaptchaAnswer string `json:"captchaAnswer" v:"max-length:16#captcha.answer_too_long" dc:"图形验证码答案，不区分大小写"`
}

// LoginRes 登录响应。mfaRequired 为 true 时没有令牌，凭 mfaTicket 调用 /mfa/verify 完成二次验证。
type LoginRes struct {
	UserId             int64    `json:"userId,string"`
	TenantId           string   `json:"tenantId"`
	Username           string   `json:"username"`
	RealName           string   `json:"realName"`
	Roles              []string `json:"roles"`
	AccessToken        string   `json:"accessToken"`
	MustChangePassword bool     `json:"mustChangePassword"`
	PasswordExpired    bool     `json:"passwordExpired" dc:"本地密码超过有效天数，登录后只能先修改密码"`
	MfaRequired        bool     `json:"mfaRequired" dc:"第一步认证通过且账号开启了二次验证，需要再提交动态码或恢复码"`
	MfaTicket          string   `json:"mfaTicket,omitempty" dc:"二次验证票据，5 分钟内有效，最多尝试 5 次"`
	MfaSetupRequired   bool     `json:"mfaSetupRequired" dc:"租户或个人策略要求开启二次验证而账号尚未绑定，登录后只能先去绑定"`
	SessionId          string   `json:"-"`
}
