// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentNode is the golang structure for table agent_node.
type AgentNode struct {
	Id                     int64       `json:"id"                     orm:"id"                      description:""`
	TenantId               string      `json:"tenantId"               orm:"tenant_id"               description:""`
	RuntimeEnvironmentId   int64       `json:"runtimeEnvironmentId"   orm:"runtime_environment_id"  description:""`
	MachineId              string      `json:"machineId"              orm:"machine_id"              description:""`
	AgentType              string      `json:"agentType"              orm:"agent_type"              description:""`
	AgentId                string      `json:"agentId"                orm:"agent_id"                description:""`
	Name                   string      `json:"name"                   orm:"name"                    description:""`
	TokenId                string      `json:"tokenId"                orm:"token_id"                description:""`
	SecretHash             string      `json:"secretHash"             orm:"secret_hash"             description:""`
	Hostname               string      `json:"hostname"               orm:"hostname"                description:""`
	Ip                     string      `json:"ip"                     orm:"ip"                      description:""`
	Version                string      `json:"version"                orm:"version"                 description:""`
	Os                     string      `json:"os"                     orm:"os"                      description:""`
	Arch                   string      `json:"arch"                   orm:"arch"                    description:""`
	Labels                 *gjson.Json `json:"labels"                 orm:"labels"                  description:""`
	Capabilities           *gjson.Json `json:"capabilities"           orm:"capabilities"            description:""`
	TotalSlots             int         `json:"totalSlots"             orm:"total_slots"             description:""`
	AvailableSlots         int         `json:"availableSlots"         orm:"available_slots"         description:""`
	ConfigRevision         int64       `json:"configRevision"         orm:"config_revision"         description:""`
	Status                 string      `json:"status"                 orm:"status"                  description:""`
	RegisteredAt           *gtime.Time `json:"registeredAt"           orm:"registered_at"           description:""`
	LastSeenAt             *gtime.Time `json:"lastSeenAt"             orm:"last_seen_at"            description:""`
	CredentialExpiresAt    *gtime.Time `json:"credentialExpiresAt"    orm:"credential_expires_at"   description:""`
	CertificateFingerprint string      `json:"certificateFingerprint" orm:"certificate_fingerprint" description:""`
	CreatedBy              int64       `json:"createdBy"              orm:"created_by"              description:""`
	UpdatedBy              int64       `json:"updatedBy"              orm:"updated_by"              description:""`
	DeletedBy              int64       `json:"deletedBy"              orm:"deleted_by"              description:""`
	CreatedAt              *gtime.Time `json:"createdAt"              orm:"created_at"              description:""`
	UpdatedAt              *gtime.Time `json:"updatedAt"              orm:"updated_at"              description:""`
	DeletedAt              *gtime.Time `json:"deletedAt"              orm:"deleted_at"              description:""`
}
