package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SecurityReq struct {
	g.Meta `path:"/security" method:"get" tags:"会员管理" summary:"查看会员账号安全" transaction:"service"`
	Id     int64 `json:"id" v:"required|min:1#user.id_required|user.id_required"`
}

type SecurityRes struct {
	Username          string            `json:"username,omitempty" dc:"当前账号名，具备账号名查看权限时返回"`
	Active            bool              `json:"active" dc:"账号当前能否登录：启用、在有效期内且未锁定"`
	Local             bool              `json:"local"`
	MfaEnabled        bool              `json:"mfaEnabled"`
	MfaRequired       bool              `json:"mfaRequired"`
	TenantMfaRequired bool              `json:"tenantMfaRequired"`
	MfaSince          string            `json:"mfaSince"`
	RecoveryCount     int               `json:"recoveryCount"`
	ChangeRequested   bool              `json:"changeRequested"`
	MustChange        bool              `json:"mustChange"`
	PasswordExpired   bool              `json:"passwordExpired"`
	PasswordChangedAt string            `json:"passwordChangedAt"`
	LockedUntil       string            `json:"lockedUntil"`
	ValidFrom         string            `json:"validFrom"`
	ValidUntil        string            `json:"validUntil"`
	Mail              string            `json:"mail"`
	MailVerified      bool              `json:"mailVerified"`
	LoginPhone        string            `json:"loginPhone"`
	PhoneVerified     bool              `json:"phoneVerified"`
	CanMail           bool              `json:"canMail"`
	CanSms            bool              `json:"canSms"`
	CanInvite         bool              `json:"canInvite"`
	Devices           []SecurityDevice  `json:"devices"`
	Bindings          []SecurityBinding `json:"bindings"`
	Events            []SecurityEvent   `json:"events"`
}
