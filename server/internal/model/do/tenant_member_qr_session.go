// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberQrSession is the golang structure of table tenant_member_qr_session for DAO operations like Where/Data.
type TenantMemberQrSession struct {
	g.Meta              `orm:"table:tenant_member_qr_session, do:true"`
	Id                  any         //
	TenantId            any         // 可信租户；ORM 显式携带并使用事务 RLS
	ProviderId          any         //
	ConfigVersion       any         //
	ScanTicketHash      any         //
	PollProofHash       any         //
	CompletionChallenge any         //
	ApprovedFlowId      any         //
	Origin              any         //
	DeviceHint          any         //
	DisplayCode         any         //
	Status              any         //
	ExpiresAt           *gtime.Time //
	ConsumedAt          *gtime.Time //
	CreatedAt           *gtime.Time //
}
