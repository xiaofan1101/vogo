// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysLoginDaily is the golang structure for table sys_login_daily.
type SysLoginDaily struct {
	TenantId   string      `json:"tenant_id"   orm:"tenant_id"   description:""`
	StatDate   *gtime.Time `json:"stat_date"   orm:"stat_date"   description:"统计日期（数据库时区的一天，和工作台的日界线一致）；没有登录的日子也有一行（0），用来认出这一天已经汇总"`
	LoginCount int64       `json:"login_count" orm:"login_count" description:"这一天的登录日志条数（成功和失败都算）"`
	CreatedAt  *gtime.Time `json:"created_at"  orm:"created_at"  description:""`
	UpdatedAt  *gtime.Time `json:"updated_at"  orm:"updated_at"  description:""`
}
