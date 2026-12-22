// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberLoginLog is the golang structure for table tenant_member_login_log.
type TenantMemberLoginLog struct {
	Id          int64       `json:"id"           orm:"id"           description:""`
	TenantId    string      `json:"tenant_id"    orm:"tenant_id"    description:""`
	MemberId    int64       `json:"member_id"    orm:"member_id"    description:""`
	Username    string      `json:"username"     orm:"username"     description:""`
	Ip          string      `json:"ip"           orm:"ip"           description:""`
	UserAgent   string      `json:"user_agent"   orm:"user_agent"   description:""`
	Success     bool        `json:"success"      orm:"success"      description:""`
	Message     string      `json:"message"      orm:"message"      description:""`
	CreatedAt   *gtime.Time `json:"created_at"   orm:"created_at"   description:""`
	Location    string      `json:"location"     orm:"location"     description:"按登录 IP 解析的归属地（国家、省、市），内网地址为“内网”，解析不到时为空"`
	DeviceHash  string      `json:"device_hash"  orm:"device_hash"  description:"登录设备标识的哈希（浏览器首次登录时生成的随机标识），只在登录成功时写入，用于识别新设备登录；空表示没有设备标识"`
	AlertReason string      `json:"alert_reason" orm:"alert_reason" description:"完成登录时识别的异常原因：device 新设备，location 新地点，both 两者，空表示未触发提醒"`
}
