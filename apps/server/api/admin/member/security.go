package member

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

type TenantMemberSecurityReq struct {
	g.Meta `path:"/security" method:"get" tags:"会员管理" summary:"查看会员账号安全" transaction:"service"`
	Id     int64 `json:"id" v:"required|min:1#user.id_required|user.id_required"`
}

type TenantMemberSecurityDevice struct {
	Key       string `json:"key"`
	IP        string `json:"ip"`
	Agent     string `json:"agent"`
	LoginTime string `json:"loginTime"`
	Method    string `json:"method"`
}
type TenantMemberSecurityBinding struct {
	Provider string `json:"provider"`
	Status   string `json:"status"`
	BoundAt  string `json:"boundAt"`
}
type TenantMemberSecurityEvent struct {
	Action      string `json:"action"`
	CreatedAt   string `json:"createdAt"`
	Actor       string `json:"actor"`
	Destination string `json:"destination"`
	Result      string `json:"result"`
}
type TenantMemberSecurityRes struct {
	Active            bool                          `json:"active" dc:"账号当前能否登录：启用、在有效期内且未锁定"`
	Local             bool                          `json:"local"`
	MfaEnabled        bool                          `json:"mfaEnabled"`
	MfaRequired       bool                          `json:"mfaRequired"`
	TenantMfaRequired bool                          `json:"tenantMfaRequired"`
	MfaSince          string                        `json:"mfaSince"`
	RecoveryCount     int                           `json:"recoveryCount"`
	ChangeRequested   bool                          `json:"changeRequested"`
	MustChange        bool                          `json:"mustChange"`
	PasswordExpired   bool                          `json:"passwordExpired"`
	PasswordChangedAt string                        `json:"passwordChangedAt"`
	LockedUntil       string                        `json:"lockedUntil"`
	ValidFrom         string                        `json:"validFrom"`
	ValidUntil        string                        `json:"validUntil"`
	Mail              string                        `json:"mail"`
	MailVerified      bool                          `json:"mailVerified"`
	LoginPhone        string                        `json:"loginPhone"`
	PhoneVerified     bool                          `json:"phoneVerified"`
	CanMail           bool                          `json:"canMail"`
	CanSms            bool                          `json:"canSms"`
	CanInvite         bool                          `json:"canInvite"`
	Devices           []TenantMemberSecurityDevice  `json:"devices"`
	Bindings          []TenantMemberSecurityBinding `json:"bindings"`
	Events            []TenantMemberSecurityEvent   `json:"events"`
}

type TenantMemberManageSecurityReq struct {
	g.Meta   `path:"/security" method:"post" tags:"会员管理" summary:"管理会员账号安全" transaction:"service"`
	Ids      []int64     `json:"ids" v:"required|max-length:100#user.ids_required|common.batch_limit"`
	Action   string      `json:"action" v:"required|max-length:32#user.security_unavailable|user.security_unavailable"`
	Device   string      `json:"device" v:"max-length:64#user.security_unavailable"`
	From     *gtime.Time `json:"from"`
	Until    *gtime.Time `json:"until"`
	Password string      `json:"password" v:"max-length:128#auth.password_input_too_long" dc:"操作人当前登录密码，只有要求重新绑定、作废恢复码、取消个人二次验证要求时需要；企业身份源账号没有本地密码，留空"`
}
type TenantMemberManageSecurityRes struct{}
