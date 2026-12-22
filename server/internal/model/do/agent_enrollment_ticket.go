// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentEnrollmentTicket is the golang structure of table agent_enrollment_ticket for DAO operations like Where/Data.
type AgentEnrollmentTicket struct {
	g.Meta               `orm:"table:agent_enrollment_ticket, do:true"`
	Id                   any         //
	TenantId             any         //
	RuntimeEnvironmentId any         //
	ConfigurationId      any         //
	TokenHash            any         //
	ExpiresAt            *gtime.Time //
	Status               any         //
	UsedAt               *gtime.Time //
	UsedMachineId        any         //
	UsedAgentId          any         //
	CreatedBy            any         //
	UpdatedBy            any         //
	DeletedBy            any         //
	CreatedAt            *gtime.Time //
	UpdatedAt            *gtime.Time //
	DeletedAt            *gtime.Time //
}
