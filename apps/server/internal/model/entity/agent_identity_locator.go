// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentIdentityLocator is the golang structure for table agent_identity_locator.
type AgentIdentityLocator struct {
	TokenId              string      `json:"token_id"               orm:"token_id"               description:""`
	TenantId             string      `json:"tenant_id"              orm:"tenant_id"              description:""`
	RuntimeEnvironmentId int64       `json:"runtime_environment_id" orm:"runtime_environment_id" description:""`
	NodeId               int64       `json:"node_id"                orm:"node_id"                description:""`
	AgentType            string      `json:"agent_type"             orm:"agent_type"             description:""`
	Status               string      `json:"status"                 orm:"status"                 description:""`
	CreatedAt            *gtime.Time `json:"created_at"             orm:"created_at"             description:""`
	UpdatedAt            *gtime.Time `json:"updated_at"             orm:"updated_at"             description:""`
}
