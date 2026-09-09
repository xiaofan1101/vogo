// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberOperationGrant is the golang structure for table tenant_member_operation_grant.
type TenantMemberOperationGrant struct {
	Id             int64       `json:"id"              orm:"id"              description:""`
	TenantId       string      `json:"tenant_id"       orm:"tenant_id"       description:"可信租户；ORM 显式携带并使用事务 RLS"`
	MemberId       int64       `json:"member_id"       orm:"member_id"       description:""`
	SessionVersion int64       `json:"session_version" orm:"session_version" description:""`
	SessionHash    string      `json:"session_hash"    orm:"session_hash"    description:""`
	ProofHash      string      `json:"proof_hash"      orm:"proof_hash"      description:""`
	Action         string      `json:"action"          orm:"action"          description:""`
	SourceKind     string      `json:"source_kind"     orm:"source_kind"     description:""`
	SourceId       int64       `json:"source_id"       orm:"source_id"       description:""`
	TargetHash     string      `json:"target_hash"     orm:"target_hash"     description:""`
	ExpiresAt      *gtime.Time `json:"expires_at"      orm:"expires_at"      description:""`
	ConsumedAt     *gtime.Time `json:"consumed_at"     orm:"consumed_at"     description:""`
}
