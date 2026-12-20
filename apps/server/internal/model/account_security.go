package model

import "github.com/gogf/gf/v2/os/gtime"

// SecurityCommand 服务端从路由确定账号类型，不接受客户端指定租户。
type SecurityCommand struct {
	Member                       bool
	IDs                          []int64
	Action, Device, OperatorCode string
	From, Until                  *gtime.Time
}

type SecurityDevice struct {
	Key       string `json:"key"`
	IP        string `json:"ip"`
	Agent     string `json:"agent"`
	LoginTime string `json:"loginTime"`
	Method    string `json:"method"`
}
type SecurityBinding struct {
	Provider string `json:"provider"`
	Status   string `json:"status"`
	BoundAt  string `json:"boundAt"`
}
type SecurityEvent struct {
	Action      string `json:"action"`
	CreatedAt   string `json:"createdAt"`
	Actor       string `json:"actor"`
	Destination string `json:"destination"`
	Result      string `json:"result"`
}
type AccountSecurity struct {
	Username          string            `json:"username,omitempty"`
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
