// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobAgent is the golang structure for table job_agent.
type JobAgent struct {
	Id                  int64       `json:"id"                    orm:"id"                    description:""`
	TenantId            string      `json:"tenant_id"             orm:"tenant_id"             description:""`
	ExecutorGroupId     int64       `json:"executor_group_id"     orm:"executor_group_id"     description:""`
	AgentId             string      `json:"agent_id"              orm:"agent_id"              description:""`
	Name                string      `json:"name"                  orm:"name"                  description:""`
	TokenId             string      `json:"token_id"              orm:"token_id"              description:""`
	SecretHash          string      `json:"secret_hash"           orm:"secret_hash"           description:""`
	Hostname            string      `json:"hostname"              orm:"hostname"              description:""`
	Ip                  string      `json:"ip"                    orm:"ip"                    description:""`
	Version             string      `json:"version"               orm:"version"               description:""`
	Os                  string      `json:"os"                    orm:"os"                    description:""`
	Arch                string      `json:"arch"                  orm:"arch"                  description:""`
	Labels              *gjson.Json `json:"labels"                orm:"labels"                description:""`
	Capabilities        *gjson.Json `json:"capabilities"          orm:"capabilities"          description:""`
	TotalSlots          int         `json:"total_slots"           orm:"total_slots"           description:""`
	AvailableSlots      int         `json:"available_slots"       orm:"available_slots"       description:""`
	Status              string      `json:"status"                orm:"status"                description:""`
	RegisteredAt        *gtime.Time `json:"registered_at"         orm:"registered_at"         description:""`
	LastSeenAt          *gtime.Time `json:"last_seen_at"          orm:"last_seen_at"          description:""`
	CredentialExpiresAt *gtime.Time `json:"credential_expires_at" orm:"credential_expires_at" description:""`
	CreatedBy           int64       `json:"created_by"            orm:"created_by"            description:""`
	UpdatedBy           int64       `json:"updated_by"            orm:"updated_by"            description:""`
	DeletedBy           int64       `json:"deleted_by"            orm:"deleted_by"            description:""`
	CreatedAt           *gtime.Time `json:"created_at"            orm:"created_at"            description:""`
	UpdatedAt           *gtime.Time `json:"updated_at"            orm:"updated_at"            description:""`
	DeletedAt           *gtime.Time `json:"deleted_at"            orm:"deleted_at"            description:""`
}
