// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberBalanceLog is the golang structure for table tenant_member_balance_log.
type TenantMemberBalanceLog struct {
	Id            int64       `json:"id"             orm:"id"             description:""`
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:""`
	MemberId      int64       `json:"member_id"      orm:"member_id"      description:""`
	ChangeType    string      `json:"change_type"    orm:"change_type"    description:""`
	Amount        int64       `json:"amount"         orm:"amount"         description:""`
	BeforeBalance int64       `json:"before_balance" orm:"before_balance" description:""`
	AfterBalance  int64       `json:"after_balance"  orm:"after_balance"  description:""`
	BizNo         string      `json:"biz_no"         orm:"biz_no"         description:""`
	Reason        string      `json:"reason"         orm:"reason"         description:""`
	CreatedBy     int64       `json:"created_by"     orm:"created_by"     description:""`
	CreatedAt     *gtime.Time `json:"created_at"     orm:"created_at"     description:""`
}
