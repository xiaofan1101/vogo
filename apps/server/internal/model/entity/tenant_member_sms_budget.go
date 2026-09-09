// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberSmsBudget is the golang structure for table tenant_member_sms_budget.
type TenantMemberSmsBudget struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:"可信租户；ORM 显式携带并使用事务 RLS"`
	BucketKind    string      `json:"bucket_kind"     orm:"bucket_kind"     description:""`
	BucketKeyHash string      `json:"bucket_key_hash" orm:"bucket_key_hash" description:""`
	WindowStart   *gtime.Time `json:"window_start"    orm:"window_start"    description:""`
	ReservedCount int64       `json:"reserved_count"  orm:"reserved_count"  description:""`
	Generation    int64       `json:"generation"      orm:"generation"      description:""`
	LastSentAt    *gtime.Time `json:"last_sent_at"    orm:"last_sent_at"    description:""`
	ExpiresAt     *gtime.Time `json:"expires_at"      orm:"expires_at"      description:""`
}
