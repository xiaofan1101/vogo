// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberIdentity is the golang structure of table tenant_member_identity for DAO operations like Where/Data.
type TenantMemberIdentity struct {
	g.Meta              `orm:"table:tenant_member_identity, do:true"`
	Id                  any         //
	TenantId            any         // 可信租户；ORM 显式携带并使用事务 RLS
	MemberId            any         //
	Provider            any         //
	IdentityNamespace   any         //
	Subject             any         //
	UnionSubject        any         //
	Status              any         //
	LastProviderId      any         //
	UpstreamGrantId     any         //
	SecurityVersion     any         //
	DisplayName         any         //
	CredentialCipher    any         //
	LastAuthenticatedAt *gtime.Time //
	CreatedAt           *gtime.Time //
	UpdatedAt           *gtime.Time //
	ReleasedAt          *gtime.Time // 会员删除满 30 天后释放这个第三方账号的时间：释放后不再占用，可以绑定给新会员，回收站恢复会员时没被别人绑定才能恢复；为空表示未释放
}
