// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentIdentityLocator is the golang structure of table agent_identity_locator for DAO operations like Where/Data.
type AgentIdentityLocator struct {
	g.Meta               `orm:"table:agent_identity_locator, do:true"`
	TokenId              any         //
	TenantId             any         //
	RuntimeEnvironmentId any         //
	NodeId               any         //
	AgentType            any         //
	Status               any         //
	CreatedAt            *gtime.Time //
	UpdatedAt            *gtime.Time //
}
