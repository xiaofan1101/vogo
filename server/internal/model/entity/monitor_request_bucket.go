// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorRequestBucket is the golang structure for table monitor_request_bucket.
type MonitorRequestBucket struct {
	Id              int64       `json:"id"               orm:"id"               description:""`
	TenantId        string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	BucketAt        *gtime.Time `json:"bucket_at"        orm:"bucket_at"        description:""`
	Method          string      `json:"method"           orm:"method"           description:""`
	Route           string      `json:"route"            orm:"route"            description:""`
	StatusClass     string      `json:"status_class"     orm:"status_class"     description:""`
	RequestCount    int64       `json:"request_count"    orm:"request_count"    description:""`
	ErrorCount      int64       `json:"error_count"      orm:"error_count"      description:""`
	SlowCount       int64       `json:"slow_count"       orm:"slow_count"       description:""`
	DurationSumMs   int64       `json:"duration_sum_ms"  orm:"duration_sum_ms"  description:""`
	DurationMaxMs   int64       `json:"duration_max_ms"  orm:"duration_max_ms"  description:""`
	DurationBuckets *gjson.Json `json:"duration_buckets" orm:"duration_buckets" description:""`
	CreatedAt       *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"       orm:"updated_at"       description:""`
}
