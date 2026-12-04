// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMember is the golang structure for table tenant_member.
type TenantMember struct {
	Id                 int64       `json:"id"                   orm:"id"                   description:""`
	TenantId           string      `json:"tenant_id"            orm:"tenant_id"            description:""`
	UserId             string      `json:"user_id"              orm:"user_id"              description:"租户内唯一且不可复用的业务用户ID"`
	Username           string      `json:"username"             orm:"username"             description:""`
	Phone              string      `json:"phone"                orm:"phone"                description:""`
	Email              string      `json:"email"                orm:"email"                description:""`
	Password           string      `json:"password"             orm:"password"             description:""`
	Nickname           string      `json:"nickname"             orm:"nickname"             description:""`
	RealName           string      `json:"real_name"            orm:"real_name"            description:"会员真实姓名"`
	Gender             int         `json:"gender"               orm:"gender"               description:""`
	Birthday           *gtime.Time `json:"birthday"             orm:"birthday"             description:"会员出生日期"`
	LevelId            int64       `json:"level_id"             orm:"level_id"             description:""`
	GroupId            int64       `json:"group_id"             orm:"group_id"             description:""`
	Points             int64       `json:"points"               orm:"points"               description:""`
	Balance            int64       `json:"balance"              orm:"balance"              description:""`
	Status             int         `json:"status"               orm:"status"               description:""`
	RegisterAt         *gtime.Time `json:"register_at"          orm:"register_at"          description:""`
	RegisterIp         string      `json:"register_ip"          orm:"register_ip"          description:""`
	LastLoginAt        *gtime.Time `json:"last_login_at"        orm:"last_login_at"        description:""`
	Remark             string      `json:"remark"               orm:"remark"               description:""`
	CreatedBy          int64       `json:"created_by"           orm:"created_by"           description:""`
	UpdatedBy          int64       `json:"updated_by"           orm:"updated_by"           description:""`
	DeletedBy          int64       `json:"deleted_by"           orm:"deleted_by"           description:""`
	CreatedAt          *gtime.Time `json:"created_at"           orm:"created_at"           description:""`
	UpdatedAt          *gtime.Time `json:"updated_at"           orm:"updated_at"           description:""`
	DeletedAt          *gtime.Time `json:"deleted_at"           orm:"deleted_at"           description:""`
	AvatarAttachmentId int64       `json:"avatar_attachment_id" orm:"avatar_attachment_id" description:"会员头像附件ID"`
	LocalLoginEnabled  bool        `json:"local_login_enabled"  orm:"local_login_enabled"  description:"仅允许已设置本地密码的会员通过密码登录；第三方与短信新会员默认关闭"`
	TermsVersion       string      `json:"terms_version"        orm:"terms_version"        description:"注册时同意的用户协议版本（协议内容的最后修改时间）；后台创建的会员为空"`
	PrivacyVersion     string      `json:"privacy_version"      orm:"privacy_version"      description:"注册时同意的隐私政策版本（政策内容的最后修改时间）；后台创建的会员为空"`
	LegalAcceptedAt    *gtime.Time `json:"legal_accepted_at"    orm:"legal_accepted_at"    description:"注册时同意用户协议和隐私政策的时间；后台创建的会员为空"`
	EmailVerifiedAt    *gtime.Time `json:"email_verified_at"    orm:"email_verified_at"    description:"会员在会员中心用邮箱验证码验证当前邮箱的时间；为空表示未验证，后台或导入修改邮箱时清空"`
	AnonymizedAt       *gtime.Time `json:"anonymized_at"        orm:"anonymized_at"        description:"删除满保留年数后清除个人数据的时间；为空表示资料完整，本人注销的会员可以用原登录方式恢复"`
}
