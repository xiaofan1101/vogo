// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMember is the golang structure of table tenant_member for DAO operations like Where/Data.
type TenantMember struct {
	g.Meta             `orm:"table:tenant_member, do:true"`
	Id                 any         //
	TenantId           any         //
	UserId             any         // 租户内唯一且不可复用的业务用户ID
	Username           any         //
	Phone              any         //
	Email              any         //
	Password           any         //
	Nickname           any         //
	RealName           any         // 会员真实姓名
	Gender             any         //
	Birthday           *gtime.Time // 会员出生日期
	LevelId            any         //
	GroupId            any         //
	Points             any         //
	Balance            any         //
	Status             any         //
	RegisterAt         *gtime.Time //
	RegisterIp         any         //
	LastLoginAt        *gtime.Time //
	Remark             any         //
	CreatedBy          any         //
	UpdatedBy          any         //
	DeletedBy          any         //
	CreatedAt          *gtime.Time //
	UpdatedAt          *gtime.Time //
	DeletedAt          *gtime.Time //
	AvatarAttachmentId any         // 会员头像附件ID
	LocalLoginEnabled  any         // 仅允许已设置本地密码的会员通过密码登录；第三方与短信新会员默认关闭
	TermsVersion       any         // 注册时同意的用户协议版本（协议内容的最后修改时间）；后台创建的会员为空
	PrivacyVersion     any         // 注册时同意的隐私政策版本（政策内容的最后修改时间）；后台创建的会员为空
	LegalAcceptedAt    *gtime.Time // 注册时同意用户协议和隐私政策的时间；后台创建的会员为空
	EmailVerifiedAt    *gtime.Time // 会员在会员中心用邮箱验证码验证当前邮箱的时间；为空表示未验证，后台或导入修改邮箱时清空
	AnonymizedAt       *gtime.Time // 删除满保留年数后清除个人数据的时间；为空表示资料完整，本人注销的会员可以用原登录方式恢复
}
