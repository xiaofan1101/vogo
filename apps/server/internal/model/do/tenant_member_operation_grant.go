// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberOperationGrant is the golang structure of table tenant_member_operation_grant for DAO operations like Where/Data.
type TenantMemberOperationGrant struct {
	g.Meta         `orm:"table:tenant_member_operation_grant, do:true"`
	Id             any         //
	TenantId       any         // 可信租户；ORM 显式携带并使用事务 RLS
	MemberId       any         //
	SessionVersion any         //
	SessionHash    any         //
	ProofHash      any         //
	Action         any         //
	SourceKind     any         //
	SourceId       any         //
	TargetHash     any         //
	ExpiresAt      *gtime.Time //
	ConsumedAt     *gtime.Time //
}
