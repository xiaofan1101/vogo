// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMember is the golang structure of table tenant_member for DAO operations like Where/Data.
type TenantMember struct {
	g.Meta                  `orm:"table:tenant_member, do:true"`
	Id                      any         //
	TenantId                any         //
	UserId                  any         // 租户内唯一且不可复用的业务用户ID
	Username                any         //
	Phone                   any         //
	Email                   any         //
	Password                any         //
	Nickname                any         //
	RealName                any         // 会员真实姓名
	Gender                  any         //
	Birthday                *gtime.Time // 会员出生日期
	LevelId                 any         //
	GroupId                 any         //
	Points                  any         //
	Balance                 any         //
	Status                  any         //
	RegisterAt              *gtime.Time //
	RegisterIp              any         //
	LastLoginAt             *gtime.Time //
	Remark                  any         //
	CreatedBy               any         //
	UpdatedBy               any         //
	DeletedBy               any         //
	CreatedAt               *gtime.Time //
	UpdatedAt               *gtime.Time //
	DeletedAt               *gtime.Time //
	AvatarAttachmentId      any         // 会员头像附件ID
	LocalLoginEnabled       any         // 仅允许已设置本地密码的会员通过密码登录；第三方与短信新会员默认关闭
	TermsVersion            any         // 注册时同意的用户协议版本（协议内容的最后修改时间）；后台创建的会员为空
	PrivacyVersion          any         // 注册时同意的隐私政策版本（政策内容的最后修改时间）；后台创建的会员为空
	LegalAcceptedAt         *gtime.Time // 注册时同意用户协议和隐私政策的时间；后台创建的会员为空
	EmailVerifiedAt         *gtime.Time // 会员在会员中心用邮箱验证码验证当前邮箱的时间；为空表示未验证，后台或导入修改邮箱时清空
	AnonymizedAt            *gtime.Time // 删除满保留年数后清除个人数据的时间；为空表示资料完整，本人注销的会员可以用原登录方式恢复
	LoginFailureResetAt     *gtime.Time // 登录失败计数重置点，由找回密码和管理员重置密码写入；之前各 IP 的密码登录失败不再计入，为空表示从未重置
	PasswordHistory         *gjson.Json // 之前用过的密码的 bcrypt 哈希（JSON 数组，新的在前），只保留历史密码检查需要的个数
	MfaSecret               any         // 二次验证（TOTP）密钥密文，用平台加密主密钥信封加密并绑定租户和会员；NULL 表示没有密钥
	MfaEnabledAt            *gtime.Time // 二次验证开启时间；NULL 表示未开启（有密钥时为待确认的绑定）
	MfaLastUsedStep         any         // 最近一次被接受的 TOTP 时间步，同一时间步及更早的动态码不能再用（防重放）
	MfaRecoveryCodes        *gjson.Json // 尚未使用的二次验证恢复码的带密钥哈希（JSON 数组），用过即删除，不保存明文
	MfaRequired             any         // 此账号需要绑定二次验证，独立于租户策略
	LockedUntil             *gtime.Time // 手动锁定截止时间
	ValidFrom               *gtime.Time // 账号生效时间
	ValidUntil              *gtime.Time // 账号失效时间
	MustChangePassword      any         // 管理员设置的密码需要本人修改
	PasswordChangeRequestId any         // 下次登录改密要求编号，0 表示无要求
	PasswordChangedAt       *gtime.Time // 本地密码最后设置时间
	ReleasedAt              *gtime.Time // 删除满 30 天后释放账号名、联系电话和登录方式的时间（每日任务写入）；释放后这几项不再占用，可以给新会员用，记录里仍保留原值，本人登录不能再恢复，回收站恢复时原值没被别人占用才能恢复。为空表示未删除或还在 30 天冷静期内
}
