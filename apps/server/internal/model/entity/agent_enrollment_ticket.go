// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentEnrollmentTicket is the golang structure for table agent_enrollment_ticket.
type AgentEnrollmentTicket struct {
	Id                   int64       `json:"id"                   orm:"id"                     description:""`
	TenantId             string      `json:"tenantId"             orm:"tenant_id"              description:""`
	RuntimeEnvironmentId int64       `json:"runtimeEnvironmentId" orm:"runtime_environment_id" description:""`
	ConfigurationId      int64       `json:"configurationId"      orm:"configuration_id"       description:""`
	TokenHash            string      `json:"tokenHash"            orm:"token_hash"             description:""`
	ExpiresAt            *gtime.Time `json:"expiresAt"            orm:"expires_at"             description:""`
	Status               string      `json:"status"               orm:"status"                 description:""`
	UsedAt               *gtime.Time `json:"usedAt"               orm:"used_at"                description:""`
	UsedMachineId        string      `json:"usedMachineId"        orm:"used_machine_id"        description:""`
	UsedAgentId          string      `json:"usedAgentId"          orm:"used_agent_id"          description:""`
	CreatedBy            int64       `json:"createdBy"            orm:"created_by"             description:""`
	UpdatedBy            int64       `json:"updatedBy"            orm:"updated_by"             description:""`
	DeletedBy            int64       `json:"deletedBy"            orm:"deleted_by"             description:""`
	CreatedAt            *gtime.Time `json:"createdAt"            orm:"created_at"             description:""`
	UpdatedAt            *gtime.Time `json:"updatedAt"            orm:"updated_at"             description:""`
	DeletedAt            *gtime.Time `json:"deletedAt"            orm:"deleted_at"             description:""`
}
