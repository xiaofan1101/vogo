// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberQrSession is the golang structure for table tenant_member_qr_session.
type TenantMemberQrSession struct {
	Id                  int64       `json:"id"                   orm:"id"                   description:""`
	TenantId            string      `json:"tenant_id"            orm:"tenant_id"            description:"可信租户；ORM 显式携带并使用事务 RLS"`
	ProviderId          int64       `json:"provider_id"          orm:"provider_id"          description:""`
	ConfigVersion       int64       `json:"config_version"       orm:"config_version"       description:""`
	ScanTicketHash      string      `json:"scan_ticket_hash"     orm:"scan_ticket_hash"     description:""`
	PollProofHash       string      `json:"poll_proof_hash"      orm:"poll_proof_hash"      description:""`
	CompletionChallenge string      `json:"completion_challenge" orm:"completion_challenge" description:""`
	ApprovedFlowId      int64       `json:"approved_flow_id"     orm:"approved_flow_id"     description:""`
	Origin              string      `json:"origin"               orm:"origin"               description:""`
	DeviceHint          string      `json:"device_hint"          orm:"device_hint"          description:""`
	DisplayCode         string      `json:"display_code"         orm:"display_code"         description:""`
	Status              string      `json:"status"               orm:"status"               description:""`
	ExpiresAt           *gtime.Time `json:"expires_at"           orm:"expires_at"           description:""`
	ConsumedAt          *gtime.Time `json:"consumed_at"          orm:"consumed_at"          description:""`
	CreatedAt           *gtime.Time `json:"created_at"           orm:"created_at"           description:""`
}
