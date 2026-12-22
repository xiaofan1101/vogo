// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorRequestDaily is the golang structure for table monitor_request_daily.
type MonitorRequestDaily struct {
	TenantId        string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	StatDate        *gtime.Time `json:"stat_date"        orm:"stat_date"        description:"统计日期（UTC 的一天）"`
	Method          string      `json:"method"           orm:"method"           description:"HTTP 方法；这一天的合计行为空"`
	Route           string      `json:"route"            orm:"route"            description:"标准化路由；这一天的合计行为空。每个汇总过的日子都有一行合计（没有请求时各项为 0），用来认出这一天已经汇总"`
	StatusClass     string      `json:"status_class"     orm:"status_class"     description:"状态类别 2xx、3xx、4xx、5xx；这一天的合计行为空"`
	RequestCount    int64       `json:"request_count"    orm:"request_count"    description:""`
	ErrorCount      int64       `json:"error_count"      orm:"error_count"      description:""`
	SlowCount       int64       `json:"slow_count"       orm:"slow_count"       description:""`
	DurationSumMs   int64       `json:"duration_sum_ms"  orm:"duration_sum_ms"  description:""`
	DurationMaxMs   int64       `json:"duration_max_ms"  orm:"duration_max_ms"  description:""`
	DurationBuckets *gjson.Json `json:"duration_buckets" orm:"duration_buckets" description:"耗时分布，各档的请求数，档位同一分钟聚合桶"`
	CreatedAt       *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"       orm:"updated_at"       description:""`
}
