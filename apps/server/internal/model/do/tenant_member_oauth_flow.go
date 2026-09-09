// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberOauthFlow is the golang structure of table tenant_member_oauth_flow for DAO operations like Where/Data.
type TenantMemberOauthFlow struct {
	g.Meta              `orm:"table:tenant_member_oauth_flow, do:true"`
	Id                  any         //
	TenantId            any         // 可信租户；ORM 显式携带并使用事务 RLS
	ProviderId          any         //
	ConfigVersion       any         //
	PlatformAppVersion  any         //
	StateHash           any         //
	BrowserHash         any         //
	CompletionChallenge any         //
	EntryHash           any         //
	ResultHash          any         //
	Purpose             any         //
	Scene               any         //
	MemberId            any         //
	SessionVersion      any         //
	SessionHash         any         //
	QrSessionId         any         //
	Origin              any         //
	ReturnPath          any         //
	Status              any         //
	PrivateCipher       any         //
	ExpiresAt           *gtime.Time //
	ResultExpiresAt     *gtime.Time //
	CreatedAt           *gtime.Time //
}
