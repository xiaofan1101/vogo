// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberBalanceLog is the golang structure of table tenant_member_balance_log for DAO operations like Where/Data.
type TenantMemberBalanceLog struct {
	g.Meta        `orm:"table:tenant_member_balance_log, do:true"`
	Id            any         //
	TenantId      any         //
	MemberId      any         //
	ChangeType    any         //
	Amount        any         //
	BeforeBalance any         //
	AfterBalance  any         //
	BizNo         any         //
	Reason        any         //
	CreatedBy     any         //
	CreatedAt     *gtime.Time //
}
