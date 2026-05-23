// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysLoginLog is the golang structure for table sys_login_log.
type SysLoginLog struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Username  string      `json:"username"   orm:"username"   description:""`
	Ip        string      `json:"ip"         orm:"ip"         description:""`
	Location  string      `json:"location"   orm:"location"   description:""`
	Browser   string      `json:"browser"    orm:"browser"    description:""`
	Os        string      `json:"os"         orm:"os"         description:""`
	Status    int         `json:"status"     orm:"status"     description:""`
	Msg       string      `json:"msg"        orm:"msg"        description:""`
	LoginTime *gtime.Time `json:"login_time" orm:"login_time" description:""`
}
