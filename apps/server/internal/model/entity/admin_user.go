// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminUser is the golang structure for table admin_user.
type AdminUser struct {
	Id                      int64       `json:"id"                         orm:"id"                         description:""`
	TenantId                string      `json:"tenant_id"                  orm:"tenant_id"                  description:""`
	Username                string      `json:"username"                   orm:"username"                   description:"用户名"`
	Password                string      `json:"password"                   orm:"password"                   description:"密码"`
	LocalLoginEnabled       bool        `json:"local_login_enabled"        orm:"local_login_enabled"        description:"本地密码登录开关；目录账号默认关闭，不允许普通资料编辑修改"`
	IdentitySourceId        int64       `json:"identity_source_id"         orm:"identity_source_id"         description:"后台账号身份源；0 为本地账号；会员账号不使用该字段"`
	RealName                string      `json:"real_name"                  orm:"real_name"                  description:"真实姓名"`
	AvatarAttachmentId      int64       `json:"avatar_attachment_id"       orm:"avatar_attachment_id"       description:"头像附件ID；NULL 表示没有设置头像，接口按附件签名下发访问地址"`
	Email                   string      `json:"email"                      orm:"email"                      description:"邮箱"`
	Phone                   string      `json:"phone"                      orm:"phone"                      description:"手机号"`
	NotificationPreferences *gjson.Json `json:"notification_preferences"   orm:"notification_preferences"   description:"站内消息推送偏好"`
	Gender                  int         `json:"gender"                     orm:"gender"                     description:"性别(0未知 1男 2女)"`
	DeptId                  int64       `json:"dept_id"                    orm:"dept_id"                    description:"账号所属部门，数据权限依据，0 表示未分配；本地账号与人员主部门一致"`
	PostIds                 string      `json:"post_ids"                   orm:"post_ids"                   description:"岗位ID列表(逗号分隔)"`
	ValidFrom               *gtime.Time `json:"valid_from"                 orm:"valid_from"                 description:"账号生效时间"`
	ValidUntil              *gtime.Time `json:"valid_until"                orm:"valid_until"                description:"账号失效时间"`
	Status                  int         `json:"status"                     orm:"status"                     description:""`
	Sort                    int         `json:"sort"                       orm:"sort"                       description:""`
	Remark                  string      `json:"remark"                     orm:"remark"                     description:""`
	CreatedBy               int64       `json:"created_by"                 orm:"created_by"                 description:""`
	UpdatedBy               int64       `json:"updated_by"                 orm:"updated_by"                 description:""`
	DeletedBy               int64       `json:"deleted_by"                 orm:"deleted_by"                 description:""`
	CreatedAt               *gtime.Time `json:"created_at"                 orm:"created_at"                 description:""`
	UpdatedAt               *gtime.Time `json:"updated_at"                 orm:"updated_at"                 description:""`
	DeletedAt               *gtime.Time `json:"deleted_at"                 orm:"deleted_at"                 description:""`
	MustChangePassword      bool        `json:"must_change_password"       orm:"must_change_password"       description:"是否要求用户下次登录后先修改密码"`
	LockedUntil             *gtime.Time `json:"locked_until"               orm:"locked_until"               description:"管理员手动锁定截止时间；为空或早于当前时间表示未锁定，不作为失败计数重置点"`
	LastLoginAt             *gtime.Time `json:"last_login_at"              orm:"last_login_at"              description:"最近一次登录成功的时间；登录不计为修改账号"`
	DeleteBatchId           int64       `json:"delete_batch_id"            orm:"delete_batch_id"            description:"当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑"`
	LoginFailureResetAt     *gtime.Time `json:"login_failure_reset_at"     orm:"login_failure_reset_at"     description:"登录失败计数重置点，由解除锁定、找回密码和平台重置租户管理员密码写入；之前各 IP 的登录失败不再计入，为空表示从未解除"`
	LockScreenPreferences   *gjson.Json `json:"lock_screen_preferences"    orm:"lock_screen_preferences"    description:"个人锁屏背景设置，NULL 表示沿用租户设置"`
	Preferences             *gjson.Json `json:"preferences"                orm:"preferences"                description:"个人偏好设置（外观、布局、语言等），只记与默认值不同的项；NULL 表示全部使用默认值"`
	MfaSecret               string      `json:"mfa_secret"                 orm:"mfa_secret"                 description:"二次验证（TOTP）密钥密文，用平台加密主密钥信封加密并绑定租户和账号；NULL 表示没有密钥"`
	MfaEnabledAt            *gtime.Time `json:"mfa_enabled_at"             orm:"mfa_enabled_at"             description:"二次验证开启时间；NULL 表示未开启（有密钥时为待确认的绑定）"`
	MfaLastUsedStep         int64       `json:"mfa_last_used_step"         orm:"mfa_last_used_step"         description:"最近一次被接受的 TOTP 时间步，同一时间步及更早的动态码不能再用（防重放）"`
	MfaRecoveryCodes        *gjson.Json `json:"mfa_recovery_codes"         orm:"mfa_recovery_codes"         description:"尚未使用的二次验证恢复码的带密钥哈希（JSON 数组），用过即删除，不保存明文"`
	PasswordChangedAt       *gtime.Time `json:"password_changed_at"        orm:"password_changed_at"        description:"本地密码最近一次设置的时间（建号、改密、重置、找回时写入），密码有效天数从这里起算"`
	PasswordHistory         *gjson.Json `json:"password_history"           orm:"password_history"           description:"之前用过的密码的 bcrypt 哈希（JSON 数组，新的在前），只保留历史密码检查需要的个数"`
	InboxClearedAt          *gtime.Time `json:"inbox_cleared_at"           orm:"inbox_cleared_at"           description:"最近一次清空收件箱的时间：收件箱只显示消息时间（COALESCE(published_at, created_at)）晚于它的消息，清空不逐条改收件记录；只往后挪，NULL 表示没清空过；清空不计为修改账号"`
	RestoreRenamedFrom      string      `json:"restore_renamed_from"       orm:"restore_renamed_from"       description:"恢复租户备份时账号名和别的管理员撞上、被自动改名前的账号名；NULL 表示没有待处理的自动改名。管理员改了这个账号的账号名或在用户列表点「已处理」时清空"`
	RestoreRenamedAt        *gtime.Time `json:"restore_renamed_at"         orm:"restore_renamed_at"         description:"恢复租户备份时自动改名的时间，和 restore_renamed_from 同时有值、同时清空"`
	PasswordChangeRequestId int64       `json:"password_change_request_id" orm:"password_change_request_id" description:"管理员发起的下次登录改密要求编号，0 表示无要求"`
	MfaRequired             bool        `json:"mfa_required"               orm:"mfa_required"               description:"此账号需要绑定二次验证，独立于租户策略"`
	EmailVerifiedAt         *gtime.Time `json:"email_verified_at"          orm:"email_verified_at"          description:"本人验证当前邮箱的时间"`
	PhoneVerifiedAt         *gtime.Time `json:"phone_verified_at"          orm:"phone_verified_at"          description:"本人验证当前手机的时间"`
}
