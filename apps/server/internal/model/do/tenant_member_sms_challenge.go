// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberSmsChallenge is the golang structure of table tenant_member_sms_challenge for DAO operations like Where/Data.
type TenantMemberSmsChallenge struct {
	g.Meta           `orm:"table:tenant_member_sms_challenge, do:true"`
	Id               any         //
	TenantId         any         // 可信租户；ORM 显式携带并使用事务 RLS
	PhoneHash        any         //
	KeyVersion       any         //
	PhoneCipher      any         //
	Purpose          any         //
	Generation       any         //
	CodeMac          any         //
	BrowserChallenge any         //
	MemberId         any         //
	SessionVersion   any         //
	SessionHash      any         //
	ConfigVersion    any         //
	Attempts         any         //
	RequestId        any         //
	SendLogId        any         //
	DeliveryStatus   any         //
	Status           any         //
	OperationHash    any         //
	ExpiresAt        *gtime.Time //
	ConsumedAt       *gtime.Time //
	CreatedAt        *gtime.Time //
}
