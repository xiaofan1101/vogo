// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// CronDistributedLock is the golang structure of table cron_distributed_lock for DAO operations like Where/Data.
type CronDistributedLock struct {
	g.Meta    `orm:"table:cron_distributed_lock, do:true"`
	LockKey   any         //
	Owner     any         //
	ExpiresAt *gtime.Time //
	UpdatedAt *gtime.Time //
}
