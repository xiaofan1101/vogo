// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysComputeAgent is the golang structure for table sys_compute_agent.
type SysComputeAgent struct {
	AgentId                string      `json:"agent_id"                orm:"agent_id"                description:""`
	Hostname               string      `json:"hostname"                orm:"hostname"                description:""`
	Version                string      `json:"version"                 orm:"version"                 description:""`
	Capabilities           *gjson.Json `json:"capabilities"            orm:"capabilities"            description:""`
	CertificateFingerprint string      `json:"certificate_fingerprint" orm:"certificate_fingerprint" description:""`
	CertificatePem         string      `json:"certificate_pem"         orm:"certificate_pem"         description:""`
	AllowedIpCidrs         *gjson.Json `json:"allowed_ip_cidrs"        orm:"allowed_ip_cidrs"        description:""`
	RegisterStatus         string      `json:"register_status"         orm:"register_status"         description:""`
	DispatchStatus         string      `json:"dispatch_status"         orm:"dispatch_status"         description:""`
	OnlineStatus           string      `json:"online_status"           orm:"online_status"           description:""`
	TotalSlots             int         `json:"total_slots"             orm:"total_slots"             description:""`
	AvailableSlots         int         `json:"available_slots"         orm:"available_slots"         description:""`
	LastSeenAt             *gtime.Time `json:"last_seen_at"            orm:"last_seen_at"            description:""`
	RegisteredAt           *gtime.Time `json:"registered_at"           orm:"registered_at"           description:""`
	UpdatedAt              *gtime.Time `json:"updated_at"              orm:"updated_at"              description:""`
	ApprovedBy             int64       `json:"approved_by"             orm:"approved_by"             description:""`
	ApprovedAt             *gtime.Time `json:"approved_at"             orm:"approved_at"             description:""`
	DisabledAt             *gtime.Time `json:"disabled_at"             orm:"disabled_at"             description:""`
	Remark                 string      `json:"remark"                  orm:"remark"                  description:""`
	AgentIp                *gjson.Json `json:"agent_ip"                orm:"agent_ip"                description:""`
}
