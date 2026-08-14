// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobTriggerIdentityLocator is the golang structure of table job_trigger_identity_locator for DAO operations like Where/Data.
type JobTriggerIdentityLocator struct {
	g.Meta    `orm:"table:job_trigger_identity_locator, do:true"`
	TokenId   any         //
	TenantId  any         //
	JobId     any         //
	Status    any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
}
