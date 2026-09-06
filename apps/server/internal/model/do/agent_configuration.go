// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentConfiguration is the golang structure of table agent_configuration for DAO operations like Where/Data.
type AgentConfiguration struct {
	g.Meta               `orm:"table:agent_configuration, do:true"`
	Id                   any         //
	TenantId             any         //
	RuntimeEnvironmentId any         //
	AgentType            any         //
	RouteStrategy        any         //
	BlockStrategy        any         //
	MaxConcurrency       any         //
	TrustedExecution     any         //
	Settings             *gjson.Json //
	Revision             any         //
	Status               any         //
	CreatedBy            any         //
	UpdatedBy            any         //
	DeletedBy            any         //
	CreatedAt            *gtime.Time //
	UpdatedAt            *gtime.Time //
	DeletedAt            *gtime.Time //
	DeleteBatchId        any         // 所属主记录删除批次；独立删除为空
}
