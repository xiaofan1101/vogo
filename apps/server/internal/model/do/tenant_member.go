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
}
