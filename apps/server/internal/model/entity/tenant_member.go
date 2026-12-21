// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMember is the golang structure for table tenant_member.
type TenantMember struct {
	Id                      int64       `json:"id"                         orm:"id"                         description:""`
	TenantId                string      `json:"tenant_id"                  orm:"tenant_id"                  description:""`
	UserId                  string      `json:"user_id"                    orm:"user_id"                    description:"租户内唯一且不可复用的业务用户ID"`
	Username                string      `json:"username"                   orm:"username"                   description:""`
	Phone                   string      `json:"phone"                      orm:"phone"                      description:""`
	Email                   string      `json:"email"                      orm:"email"                      description:""`
	Password                string      `json:"password"                   orm:"password"                   description:""`
	Nickname                string      `json:"nickname"                   orm:"nickname"                   description:""`
	RealName                string      `json:"real_name"                  orm:"real_name"                  description:"会员真实姓名"`
	Gender                  int         `json:"gender"                     orm:"gender"                     description:""`
	Birthday                *gtime.Time `json:"birthday"                   orm:"birthday"                   description:"会员出生日期"`
	LevelId                 int64       `json:"level_id"                   orm:"level_id"                   description:""`
	GroupId                 int64       `json:"group_id"                   orm:"group_id"                   description:""`
	Points                  int64       `json:"points"                     orm:"points"                     description:""`
	Balance                 int64       `json:"balance"                    orm:"balance"                    description:""`
	Status                  int         `json:"status"                     orm:"status"                     description:""`
	RegisterAt              *gtime.Time `json:"register_at"                orm:"register_at"                description:""`
	RegisterIp              string      `json:"register_ip"                orm:"register_ip"                description:""`
	LastLoginAt             *gtime.Time `json:"last_login_at"              orm:"last_login_at"              description:""`
	Remark                  string      `json:"remark"                     orm:"remark"                     description:""`
	CreatedBy               int64       `json:"created_by"                 orm:"created_by"                 description:""`
	UpdatedBy               int64       `json:"updated_by"                 orm:"updated_by"                 description:""`
	DeletedBy               int64       `json:"deleted_by"                 orm:"deleted_by"                 description:""`
	CreatedAt               *gtime.Time `json:"created_at"                 orm:"created_at"                 description:""`
	UpdatedAt               *gtime.Time `json:"updated_at"                 orm:"updated_at"                 description:""`
	DeletedAt               *gtime.Time `json:"deleted_at"                 orm:"deleted_at"                 description:""`
	AvatarAttachmentId      int64       `json:"avatar_attachment_id"       orm:"avatar_attachment_id"       description:"会员头像附件ID"`
	LocalLoginEnabled       bool        `json:"local_login_enabled"        orm:"local_login_enabled"        description:"仅允许已设置本地密码的会员通过密码登录；第三方与短信新会员默认关闭"`
	TermsVersion            string      `json:"terms_version"              orm:"terms_version"              description:"注册时同意的用户协议版本（协议内容的最后修改时间）；后台创建的会员为空"`
	PrivacyVersion          string      `json:"privacy_version"            orm:"privacy_version"            description:"注册时同意的隐私政策版本（政策内容的最后修改时间）；后台创建的会员为空"`
	LegalAcceptedAt         *gtime.Time `json:"legal_accepted_at"          orm:"legal_accepted_at"          description:"注册时同意用户协议和隐私政策的时间；后台创建的会员为空"`
	EmailVerifiedAt         *gtime.Time `json:"email_verified_at"          orm:"email_verified_at"          description:"会员在会员中心用邮箱验证码验证当前邮箱的时间；为空表示未验证，后台或导入修改邮箱时清空"`
	AnonymizedAt            *gtime.Time `json:"anonymized_at"              orm:"anonymized_at"              description:"删除满保留年数后清除个人数据的时间；为空表示资料完整，本人注销的会员可以用原登录方式恢复"`
	LoginFailureResetAt     *gtime.Time `json:"login_failure_reset_at"     orm:"login_failure_reset_at"     description:"登录失败计数重置点，由找回密码和管理员重置密码写入；之前各 IP 的密码登录失败不再计入，为空表示从未重置"`
	PasswordHistory         *gjson.Json `json:"password_history"           orm:"password_history"           description:"之前用过的密码的 bcrypt 哈希（JSON 数组，新的在前），只保留历史密码检查需要的个数"`
	MfaSecret               string      `json:"mfa_secret"                 orm:"mfa_secret"                 description:"二次验证（TOTP）密钥密文，用平台加密主密钥信封加密并绑定租户和会员；NULL 表示没有密钥"`
	MfaEnabledAt            *gtime.Time `json:"mfa_enabled_at"             orm:"mfa_enabled_at"             description:"二次验证开启时间；NULL 表示未开启（有密钥时为待确认的绑定）"`
	MfaLastUsedStep         int64       `json:"mfa_last_used_step"         orm:"mfa_last_used_step"         description:"最近一次被接受的 TOTP 时间步，同一时间步及更早的动态码不能再用（防重放）"`
	MfaRecoveryCodes        *gjson.Json `json:"mfa_recovery_codes"         orm:"mfa_recovery_codes"         description:"尚未使用的二次验证恢复码的带密钥哈希（JSON 数组），用过即删除，不保存明文"`
	MfaRequired             bool        `json:"mfa_required"               orm:"mfa_required"               description:"此账号需要绑定二次验证，独立于租户策略"`
	LockedUntil             *gtime.Time `json:"locked_until"               orm:"locked_until"               description:"手动锁定截止时间"`
	ValidFrom               *gtime.Time `json:"valid_from"                 orm:"valid_from"                 description:"账号生效时间"`
	ValidUntil              *gtime.Time `json:"valid_until"                orm:"valid_until"                description:"账号失效时间"`
	MustChangePassword      bool        `json:"must_change_password"       orm:"must_change_password"       description:"管理员设置的密码需要本人修改"`
	PasswordChangeRequestId int64       `json:"password_change_request_id" orm:"password_change_request_id" description:"下次登录改密要求编号，0 表示无要求"`
	PasswordChangedAt       *gtime.Time `json:"password_changed_at"        orm:"password_changed_at"        description:"本地密码最后设置时间"`
	ReleasedAt              *gtime.Time `json:"released_at"                orm:"released_at"                description:"删除满 30 天后释放账号名、联系电话和登录方式的时间（每日任务写入）；释放后这几项不再占用，可以给新会员用，记录里仍保留原值，本人登录不能再恢复，回收站恢复时原值没被别人占用才能恢复。为空表示未删除或还在 30 天冷静期内"`
}
