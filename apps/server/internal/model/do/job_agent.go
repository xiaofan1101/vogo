// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobAgent is the golang structure of table job_agent for DAO operations like Where/Data.
type JobAgent struct {
	g.Meta              `orm:"table:job_agent, do:true"`
	Id                  any         //
	TenantId            any         //
	ExecutorGroupId     any         //
	AgentId             any         //
	Name                any         //
	TokenId             any         //
	SecretHash          any         //
	Hostname            any         //
	Ip                  any         //
	Version             any         //
	Os                  any         //
	Arch                any         //
	Labels              *gjson.Json //
	Capabilities        *gjson.Json //
	TotalSlots          any         //
	AvailableSlots      any         //
	Status              any         //
	RegisteredAt        *gtime.Time //
	LastSeenAt          *gtime.Time //
	CredentialExpiresAt *gtime.Time //
	CreatedBy           any         //
	UpdatedBy           any         //
	DeletedBy           any         //
	CreatedAt           *gtime.Time //
	UpdatedAt           *gtime.Time //
	DeletedAt           *gtime.Time //
}
