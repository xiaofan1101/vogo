// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentEnrollmentTicket is the golang structure for table agent_enrollment_ticket.
type AgentEnrollmentTicket struct {
	Id                   int64       `json:"id"                     orm:"id"                     description:""`
	TenantId             string      `json:"tenant_id"              orm:"tenant_id"              description:""`
	RuntimeEnvironmentId int64       `json:"runtime_environment_id" orm:"runtime_environment_id" description:""`
	ConfigurationId      int64       `json:"configuration_id"       orm:"configuration_id"       description:""`
	TokenHash            string      `json:"token_hash"             orm:"token_hash"             description:""`
	ExpiresAt            *gtime.Time `json:"expires_at"             orm:"expires_at"             description:""`
	Status               string      `json:"status"                 orm:"status"                 description:""`
	UsedAt               *gtime.Time `json:"used_at"                orm:"used_at"                description:""`
	UsedMachineId        string      `json:"used_machine_id"        orm:"used_machine_id"        description:""`
	UsedAgentId          string      `json:"used_agent_id"          orm:"used_agent_id"          description:""`
	CreatedBy            int64       `json:"created_by"             orm:"created_by"             description:""`
	UpdatedBy            int64       `json:"updated_by"             orm:"updated_by"             description:""`
	DeletedBy            int64       `json:"deleted_by"             orm:"deleted_by"             description:""`
	CreatedAt            *gtime.Time `json:"created_at"             orm:"created_at"             description:""`
	UpdatedAt            *gtime.Time `json:"updated_at"             orm:"updated_at"             description:""`
	DeletedAt            *gtime.Time `json:"deleted_at"             orm:"deleted_at"             description:""`
}
