// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorRequestDaily is the golang structure of table monitor_request_daily for DAO operations like Where/Data.
type MonitorRequestDaily struct {
	g.Meta          `orm:"table:monitor_request_daily, do:true"`
	TenantId        any         //
	StatDate        *gtime.Time // 统计日期（UTC 的一天）
	Method          any         // HTTP 方法；这一天的合计行为空
	Route           any         // 标准化路由；这一天的合计行为空。每个汇总过的日子都有一行合计（没有请求时各项为 0），用来认出这一天已经汇总
	StatusClass     any         // 状态类别 2xx、3xx、4xx、5xx；这一天的合计行为空
	RequestCount    any         //
	ErrorCount      any         //
	SlowCount       any         //
	DurationSumMs   any         //
	DurationMaxMs   any         //
	DurationBuckets *gjson.Json // 耗时分布，各档的请求数，档位同一分钟聚合桶
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
}
