package system

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

type UserSecurityReq struct {
	g.Meta `path:"/security" method:"get" tags:"用户管理" summary:"查看用户账号安全" transaction:"service"`
	Id     int64 `json:"id" v:"required|min:1#user.id_required|user.id_required"`
}

type UserSecurityDevice struct {
	Key       string `json:"key"`
	IP        string `json:"ip"`
	Agent     string `json:"agent"`
	LoginTime string `json:"loginTime"`
	Method    string `json:"method"`
}
type UserSecurityBinding struct {
	Provider string `json:"provider"`
	Status   string `json:"status"`
	BoundAt  string `json:"boundAt"`
}
type UserSecurityEvent struct {
	Action      string `json:"action"`
	CreatedAt   string `json:"createdAt"`
	Actor       string `json:"actor"`
	Destination string `json:"destination"`
	Result      string `json:"result"`
}
type UserSecurityRes struct {
	Active            bool                  `json:"active" dc:"账号当前能否登录：启用、在有效期内且未锁定"`
	Local             bool                  `json:"local"`
	MfaEnabled        bool                  `json:"mfaEnabled"`
	MfaRequired       bool                  `json:"mfaRequired"`
	TenantMfaRequired bool                  `json:"tenantMfaRequired"`
	MfaSince          string                `json:"mfaSince"`
	RecoveryCount     int                   `json:"recoveryCount"`
	ChangeRequested   bool                  `json:"changeRequested"`
	MustChange        bool                  `json:"mustChange"`
	PasswordExpired   bool                  `json:"passwordExpired"`
	PasswordChangedAt string                `json:"passwordChangedAt"`
	LockedUntil       string                `json:"lockedUntil"`
	ValidFrom         string                `json:"validFrom"`
	ValidUntil        string                `json:"validUntil"`
	Mail              string                `json:"mail"`
	MailVerified      bool                  `json:"mailVerified"`
	LoginPhone        string                `json:"loginPhone"`
	PhoneVerified     bool                  `json:"phoneVerified"`
	CanMail           bool                  `json:"canMail"`
	CanSms            bool                  `json:"canSms"`
	CanInvite         bool                  `json:"canInvite"`
	Devices           []UserSecurityDevice  `json:"devices"`
	Bindings          []UserSecurityBinding `json:"bindings"`
	Events            []UserSecurityEvent   `json:"events"`
}

type UserManageSecurityReq struct {
	g.Meta       `path:"/security" method:"post" tags:"用户管理" summary:"管理用户账号安全" transaction:"service"`
	Ids          []int64     `json:"ids" v:"required|max-length:100#user.ids_required|common.batch_limit"`
	Action       string      `json:"action" v:"required|max-length:32#user.security_unavailable|user.security_unavailable"`
	Device       string      `json:"device" v:"max-length:64#user.security_unavailable"`
	From         *gtime.Time `json:"from"`
	Until        *gtime.Time `json:"until"`
	OperatorCode string      `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
}
type UserManageSecurityRes struct{}

type UserVerifyContactReq struct {
	g.Meta   `path:"/verify-contact" method:"post" tags:"个人中心" summary:"确认本人联系方式" transaction:"service"`
	Channel  string `json:"channel" v:"required|in:email,sms|max-length:5#user.security_unavailable|user.security_unavailable|user.security_unavailable"`
	Code     string `json:"code" v:"required|length:6,6#auth.reset_code_invalid|auth.reset_code_invalid"`
	Password string `json:"password" v:"required|max-length:128#auth.login_password_required|auth.password_input_too_long" dc:"本人当前登录密码，仅支持本地账号"`
}
type UserVerifyContactRes struct{}
