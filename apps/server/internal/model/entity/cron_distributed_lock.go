// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// CronDistributedLock is the golang structure for table cron_distributed_lock.
type CronDistributedLock struct {
	LockKey   string      `json:"lock_key"   orm:"lock_key"   description:""`
	Owner     string      `json:"owner"      orm:"owner"      description:""`
	ExpiresAt *gtime.Time `json:"expires_at" orm:"expires_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
}
