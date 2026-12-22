// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysLoginDaily is the golang structure of table sys_login_daily for DAO operations like Where/Data.
type SysLoginDaily struct {
	g.Meta     `orm:"table:sys_login_daily, do:true"`
	TenantId   any         //
	StatDate   *gtime.Time // 统计日期（数据库时区的一天，和工作台的日界线一致）；没有登录的日子也有一行（0），用来认出这一天已经汇总
	LoginCount any         // 这一天的登录日志条数（成功和失败都算）
	CreatedAt  *gtime.Time //
	UpdatedAt  *gtime.Time //
}
