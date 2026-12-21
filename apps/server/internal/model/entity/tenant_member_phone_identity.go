// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberPhoneIdentity is the golang structure for table tenant_member_phone_identity.
type TenantMemberPhoneIdentity struct {
	Id              int64       `json:"id"               orm:"id"               description:""`
	TenantId        string      `json:"tenant_id"        orm:"tenant_id"        description:"可信租户；ORM 显式携带并使用事务 RLS"`
	MemberId        int64       `json:"member_id"        orm:"member_id"        description:""`
	PhoneCipher     string      `json:"phone_cipher"     orm:"phone_cipher"     description:""`
	PhoneHash       string      `json:"phone_hash"       orm:"phone_hash"       description:""`
	HashKeyVersion  string      `json:"hash_key_version" orm:"hash_key_version" description:""`
	PhoneMasked     string      `json:"phone_masked"     orm:"phone_masked"     description:""`
	Status          string      `json:"status"           orm:"status"           description:""`
	VerifiedAt      *gtime.Time `json:"verified_at"      orm:"verified_at"      description:""`
	SecurityVersion int64       `json:"security_version" orm:"security_version" description:""`
	CreatedAt       *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"       orm:"updated_at"       description:""`
	ReleasedAt      *gtime.Time `json:"released_at"      orm:"released_at"      description:"会员删除满 30 天后释放这个登录手机号的时间：释放后不再占用，可以给新会员注册或绑定，回收站恢复会员时没被别人用上才能恢复；为空表示未释放"`
}
