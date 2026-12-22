// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberLoginLog is the golang structure of table tenant_member_login_log for DAO operations like Where/Data.
type TenantMemberLoginLog struct {
	g.Meta      `orm:"table:tenant_member_login_log, do:true"`
	Id          any         //
	TenantId    any         //
	MemberId    any         //
	Username    any         //
	Ip          any         //
	UserAgent   any         //
	Success     any         //
	Message     any         //
	CreatedAt   *gtime.Time //
	Location    any         // 按登录 IP 解析的归属地（国家、省、市），内网地址为“内网”，解析不到时为空
	DeviceHash  any         // 登录设备标识的哈希（浏览器首次登录时生成的随机标识），只在登录成功时写入，用于识别新设备登录；空表示没有设备标识
	AlertReason any         // 完成登录时识别的异常原因：device 新设备，location 新地点，both 两者，空表示未触发提醒
}
