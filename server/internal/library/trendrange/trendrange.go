// Package trendrange 是资源趋势图共用的时间范围（1 小时、24 小时、7 天、30 天）和分段方法。
// Server 节点和 Agent 节点的趋势用同一套，图上的点对得上。
package trendrange

import (
	"fmt"
	"strings"
	"time"
)

// Range 是一次查询的时间范围：从 Since 到 Until，每隔 Interval 一个点，最多 MaxPoints 个整段。
type Range struct {
	Name      string
	Since     time.Time
	Until     time.Time
	Interval  string
	MaxPoints int
}

// Resolve 按名字取时间范围，到 now 为止；不认识的名字按 24 小时。
func Resolve(value string, now time.Time) Range {
	now = now.UTC()
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1h":
		return Range{Name: "1h", Since: now.Add(-time.Hour), Until: now, Interval: "5 minutes", MaxPoints: 12}
	case "7d":
		return Range{Name: "7d", Since: now.Add(-7 * 24 * time.Hour), Until: now, Interval: "6 hours", MaxPoints: 28}
	case "30d":
		// 点间隔写成小时：趋势按「起点 + 间隔」逐点推，'1 day' 在有夏令时的时区里会是 23 或 25 小时，和 date_bin 的分段对不上。
		return Range{Name: "30d", Since: now.Add(-30 * 24 * time.Hour), Until: now, Interval: "24 hours", MaxPoints: 30}
	default:
		return Range{Name: "24h", Since: now.Add(-24 * time.Hour), Until: now, Interval: "1 hour", MaxPoints: 24}
	}
}

// PointsSQL 是趋势的时间段 points(at, lo, hi)：按 date_bin 对齐，首尾两段截到查询范围内。since、until 是起止时间的参数序号。
func PointsSQL(interval string, since, until int) string {
	return fmt.Sprintf(`WITH points AS (
				SELECT at, GREATEST(at, $%[2]d::timestamptz) AS lo, LEAST(at + INTERVAL '%[1]s', $%[3]d::timestamptz) AS hi
				  FROM generate_series(date_bin(INTERVAL '%[1]s', $%[2]d::timestamptz, TIMESTAMPTZ '1970-01-01'), $%[3]d::timestamptz, INTERVAL '%[1]s') AS at
			)`, interval, since, until)
}
