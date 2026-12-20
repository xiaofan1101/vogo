package v1

import (
	memberapi "vogo/api/admin/member"
)

// Item 会员列表项。
type Item struct {
	MfaEnabled              bool   `json:"mfaEnabled"`
	HasLocalPassword        bool   `json:"hasLocalPassword"`
	PasswordChangeRequested bool   `json:"passwordChangeRequested"`
	IsLocked                bool   `json:"isLocked"`
	LockedUntil             string `json:"lockedUntil"`
	ValidFrom               string `json:"validFrom"`
	ValidUntil              string `json:"validUntil"`

	memberapi.AuditInfo
	Id                 int64  `json:"id,string"`
	UserId             string `json:"userId"`
	Username           string `json:"username"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	EmailVerified      bool   `json:"emailVerified" dc:"邮箱是否已由会员在会员中心用验证码验证；后台或导入改邮箱后变为未验证"`
	Nickname           string `json:"nickname"`
	RealName           string `json:"realName"`
	AvatarAttachmentId int64  `json:"avatarAttachmentId,string"`
	AvatarUrl          string `json:"avatarUrl"`
	Gender             int    `json:"gender" v:"in:0,1,2#member.gender_value_invalid"`
	Birthday           string `json:"birthday"`
	LevelId            int64  `json:"levelId,string"`
	LevelName          string `json:"levelName"`
	GroupId            int64  `json:"groupId,string"`
	GroupName          string `json:"groupName"`
	Points             int64  `json:"points"`
	Balance            int64  `json:"balance"`
	Status             int    `json:"status"`
	RegisterAt         string `json:"registerAt"`
	RegisterIp         string `json:"registerIp"`
	LastLoginAt        string `json:"lastLoginAt"`
	Remark             string `json:"remark"`
	// 注册时同意的协议版本和同意时间，只读；后台创建、导入的会员为空。
	TermsVersion    string `json:"termsVersion" dc:"注册时同意的用户协议版本"`
	PrivacyVersion  string `json:"privacyVersion" dc:"注册时同意的隐私政策版本"`
	LegalAcceptedAt string `json:"legalAcceptedAt" dc:"注册时同意用户协议和隐私政策的时间"`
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

type Fields struct {
	Username           string `json:"username" v:"required|max-length:100#member.username_required|member.username_too_long"`
	Phone              string `json:"phone" v:"max-length:32#member.phone_too_long"`
	Email              string `json:"email" v:"max-length:160#common.email_too_long"`
	Password           string `json:"password" v:"max-length:128#auth.password_input_too_long"`
	Nickname           string `json:"nickname" v:"max-length:100#member.nickname_too_long"`
	RealName           string `json:"realName" v:"length:0,100#member.real_name_too_long"`
	AvatarAttachmentId int64  `json:"avatarAttachmentId"`
	Gender             int    `json:"gender"`
	Birthday           string `json:"birthday" v:"length:0,10#member.birthday_invalid"`
	LevelId            int64  `json:"levelId"`
	GroupId            int64  `json:"groupId"`
	Status             int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark             string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
