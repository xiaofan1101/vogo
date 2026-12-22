// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentRuntimeEnvironment is the golang structure of table agent_runtime_environment for DAO operations like Where/Data.
type AgentRuntimeEnvironment struct {
	g.Meta        `orm:"table:agent_runtime_environment, do:true"`
	Id            any         //
	TenantId      any         //
	Code          any         //
	Name          any         //
	Description   any         //
	IsDefault     any         //
	Status        any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	DeletedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
	DeleteBatchId any         // 所属主记录删除批次；独立删除为空
}
