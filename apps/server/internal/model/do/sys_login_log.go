// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysLoginLog is the golang structure of table sys_login_log for DAO operations like Where/Data.
type SysLoginLog struct {
	g.Meta      `orm:"table:sys_login_log, do:true"`
	Id          any         //
	TenantId    any         //
	UserId      any         // 登录账号 ID：登录时对应到本地账号才写入，否则为 0；弱关系，账号删除后日志保留。“仅本人”数据范围按它过滤，不按会被修改的用户名
	Username    any         //
	Ip          any         //
	Location    any         //
	Browser     any         //
	Os          any         //
	Status      any         //
	Msg         any         //
	LoginTime   *gtime.Time //
	DeviceHash  any         // 登录设备标识的哈希（浏览器首次登录时生成的随机标识），只在登录成功时写入，用于识别新设备登录；空表示没有设备标识
	AlertReason any         // 完成登录时识别的异常原因：device 新设备，location 新地点，both 两者，空表示未触发提醒
}
