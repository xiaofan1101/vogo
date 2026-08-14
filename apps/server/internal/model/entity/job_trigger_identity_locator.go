// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// JobTriggerIdentityLocator is the golang structure for table job_trigger_identity_locator.
type JobTriggerIdentityLocator struct {
	TokenId   string      `json:"token_id"   orm:"token_id"   description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	JobId     int64       `json:"job_id"     orm:"job_id"     description:""`
	Status    string      `json:"status"     orm:"status"     description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
}
