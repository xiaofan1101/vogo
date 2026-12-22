// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminUser is the golang structure of table admin_user for DAO operations like Where/Data.
type AdminUser struct {
	g.Meta                  `orm:"table:admin_user, do:true"`
	Id                      any         //
	TenantId                any         //
	Username                any         // 用户名
	Password                any         // 密码
	LocalLoginEnabled       any         // 本地密码登录开关；目录账号默认关闭，不允许普通资料编辑修改
	IdentitySourceId        any         // 后台账号身份源；0 为本地账号；会员账号不使用该字段
	RealName                any         // 真实姓名
	AvatarAttachmentId      any         // 头像附件ID；NULL 表示没有设置头像，接口按附件签名下发访问地址
	Email                   any         // 邮箱
	Phone                   any         // 手机号
	NotificationPreferences *gjson.Json // 站外通知开关：accountSecurity 账户安全、systemMessage 系统消息、todoTask 待办任务；只管邮件、短信和机器人私信，站内信始终保留
	Gender                  any         // 性别(0未知 1男 2女)
	DeptId                  any         // 账号所属部门，数据权限依据，0 表示未分配；本地账号与人员主部门一致
	PostIds                 any         // 岗位ID列表(逗号分隔)
	ValidFrom               *gtime.Time // 账号生效时间
	ValidUntil              *gtime.Time // 账号失效时间
	Status                  any         //
	Remark                  any         //
	CreatedBy               any         //
	UpdatedBy               any         //
	DeletedBy               any         //
	CreatedAt               *gtime.Time //
	UpdatedAt               *gtime.Time //
	DeletedAt               *gtime.Time //
	MustChangePassword      any         // 是否要求用户下次登录后先修改密码
	LockedUntil             *gtime.Time // 管理员手动锁定截止时间；为空或早于当前时间表示未锁定，不作为失败计数重置点
	LastLoginAt             *gtime.Time // 最近一次登录成功的时间；登录不计为修改账号
	DeleteBatchId           any         // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
	LoginFailureResetAt     *gtime.Time // 登录失败计数重置点，由解除锁定、找回密码和平台重置租户管理员密码写入；之前各 IP 的登录失败不再计入，为空表示从未解除
	LockScreenPreferences   *gjson.Json // 个人锁屏背景设置，NULL 表示沿用租户设置
	Preferences             *gjson.Json // 个人偏好设置（外观、布局、语言等），只记与默认值不同的项；NULL 表示全部使用默认值
	MfaSecret               any         // 二次验证（TOTP）密钥密文，用平台加密主密钥信封加密并绑定租户和账号；NULL 表示没有密钥
	MfaEnabledAt            *gtime.Time // 二次验证开启时间；NULL 表示未开启（有密钥时为待确认的绑定）
	MfaLastUsedStep         any         // 最近一次被接受的 TOTP 时间步，同一时间步及更早的动态码不能再用（防重放）
	MfaRecoveryCodes        *gjson.Json // 尚未使用的二次验证恢复码的带密钥哈希（JSON 数组），用过即删除，不保存明文
	PasswordChangedAt       *gtime.Time // 本地密码最近一次设置的时间（建号、改密、重置、找回时写入），密码有效天数从这里起算
	PasswordHistory         *gjson.Json // 之前用过的密码的 bcrypt 哈希（JSON 数组，新的在前），只保留历史密码检查需要的个数
	InboxClearedAt          *gtime.Time // 最近一次清空收件箱的时间：收件箱只显示消息时间（COALESCE(published_at, created_at)）晚于它的消息，清空不逐条改收件记录；只往后挪，NULL 表示没清空过；清空不计为修改账号
	RestoreRenamedFrom      any         // 恢复租户备份时账号名和别的管理员撞上、被自动改名前的账号名；NULL 表示没有待处理的自动改名。管理员改了这个账号的账号名或在用户列表点「已处理」时清空
	RestoreRenamedAt        *gtime.Time // 恢复租户备份时自动改名的时间，和 restore_renamed_from 同时有值、同时清空
	PasswordChangeRequestId any         // 管理员发起的下次登录改密要求编号，0 表示无要求
	MfaRequired             any         // 此账号需要绑定二次验证，独立于租户策略
	EmailVerifiedAt         *gtime.Time // 本人验证当前邮箱的时间
	PhoneVerifiedAt         *gtime.Time // 本人验证当前手机的时间
}
