// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiUsageDaily is the golang structure for table open_api_usage_daily.
type OpenApiUsageDaily struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	StatDate      *gtime.Time `json:"stat_date"       orm:"stat_date"       description:"UTC 自然日"`
	AppId         int64       `json:"app_id"          orm:"app_id"          description:"调用方应用，允许失联的弱引用；公开接口为 0"`
	ApiCode       string      `json:"api_code"        orm:"api_code"        description:""`
	Total         int64       `json:"total"           orm:"total"           description:""`
	Ok            int64       `json:"ok"              orm:"ok"              description:""`
	Denied        int64       `json:"denied"          orm:"denied"          description:""`
	Limited       int64       `json:"limited"         orm:"limited"         description:""`
	Error         int64       `json:"error"           orm:"error"           description:""`
	DurationMsSum int64       `json:"duration_ms_sum" orm:"duration_ms_sum" description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
}
