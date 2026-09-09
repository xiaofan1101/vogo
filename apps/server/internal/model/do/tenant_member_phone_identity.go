// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberPhoneIdentity is the golang structure of table tenant_member_phone_identity for DAO operations like Where/Data.
type TenantMemberPhoneIdentity struct {
	g.Meta          `orm:"table:tenant_member_phone_identity, do:true"`
	Id              any         //
	TenantId        any         // 可信租户；ORM 显式携带并使用事务 RLS
	MemberId        any         //
	PhoneCipher     any         //
	PhoneHash       any         //
	HashKeyVersion  any         //
	PhoneMasked     any         //
	Status          any         //
	VerifiedAt      *gtime.Time //
	SecurityVersion any         //
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
}
