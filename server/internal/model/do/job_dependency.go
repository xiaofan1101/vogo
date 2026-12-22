// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobDependency is the golang structure of table job_dependency for DAO operations like Where/Data.
type JobDependency struct {
	g.Meta        `orm:"table:job_dependency, do:true"`
	Id            any         //
	TenantId      any         //
	ParentJobId   any         //
	ChildJobId    any         //
	Condition     any         //
	Sort          any         //
	Status        any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	DeletedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
	DeleteBatchId any         // 所属主记录删除批次；独立删除为空
}
