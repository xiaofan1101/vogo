// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorRequestBucket is the golang structure of table monitor_request_bucket for DAO operations like Where/Data.
type MonitorRequestBucket struct {
	g.Meta          `orm:"table:monitor_request_bucket, do:true"`
	Id              any         //
	TenantId        any         //
	BucketAt        *gtime.Time //
	Method          any         //
	Route           any         //
	StatusClass     any         //
	RequestCount    any         //
	ErrorCount      any         //
	SlowCount       any         //
	DurationSumMs   any         //
	DurationMaxMs   any         //
	DurationBuckets *gjson.Json //
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
}
