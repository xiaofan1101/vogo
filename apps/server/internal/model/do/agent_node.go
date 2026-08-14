// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentNode is the golang structure of table agent_node for DAO operations like Where/Data.
type AgentNode struct {
	g.Meta                 `orm:"table:agent_node, do:true"`
	Id                     any         //
	TenantId               any         //
	RuntimeEnvironmentId   any         //
	MachineId              any         //
	AgentType              any         //
	AgentId                any         //
	Name                   any         //
	TokenId                any         //
	SecretHash             any         //
	Hostname               any         //
	Ip                     any         //
	Version                any         //
	Os                     any         //
	Arch                   any         //
	Labels                 *gjson.Json //
	Capabilities           *gjson.Json //
	TotalSlots             any         //
	AvailableSlots         any         //
	ConfigRevision         any         //
	Status                 any         //
	RegisteredAt           *gtime.Time //
	LastSeenAt             *gtime.Time //
	CredentialExpiresAt    *gtime.Time //
	CertificateFingerprint any         //
	CreatedBy              any         //
	UpdatedBy              any         //
	DeletedBy              any         //
	CreatedAt              *gtime.Time //
	UpdatedAt              *gtime.Time //
	DeletedAt              *gtime.Time //
}
