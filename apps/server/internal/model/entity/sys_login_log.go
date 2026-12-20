// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysLoginLog is the golang structure for table sys_login_log.
type SysLoginLog struct {
	Id          int64       `json:"id"           orm:"id"           description:""`
	TenantId    string      `json:"tenant_id"    orm:"tenant_id"    description:""`
	UserId      int64       `json:"user_id"      orm:"user_id"      description:"登录账号 ID：登录时对应到本地账号才写入，否则为 0；弱关系，账号删除后日志保留。“仅本人”数据范围按它过滤，不按会被修改的用户名"`
	Username    string      `json:"username"     orm:"username"     description:""`
	Ip          string      `json:"ip"           orm:"ip"           description:""`
	Location    string      `json:"location"     orm:"location"     description:""`
	Browser     string      `json:"browser"      orm:"browser"      description:""`
	Os          string      `json:"os"           orm:"os"           description:""`
	Status      int         `json:"status"       orm:"status"       description:""`
	Msg         string      `json:"msg"          orm:"msg"          description:""`
	LoginTime   *gtime.Time `json:"login_time"   orm:"login_time"   description:""`
	DeviceHash  string      `json:"device_hash"  orm:"device_hash"  description:"登录设备标识的哈希（浏览器首次登录时生成的随机标识），只在登录成功时写入，用于识别新设备登录；空表示没有设备标识"`
	AlertReason string      `json:"alert_reason" orm:"alert_reason" description:"完成登录时识别的异常原因：device 新设备，location 新地点，both 两者，空表示未触发提醒"`
}
