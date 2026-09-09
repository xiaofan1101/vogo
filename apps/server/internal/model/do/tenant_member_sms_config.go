// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberSmsConfig is the golang structure of table tenant_member_sms_config for DAO operations like Where/Data.
type TenantMemberSmsConfig struct {
	g.Meta                `orm:"table:tenant_member_sms_config, do:true"`
	Id                    any         //
	TenantId              any         // 可信租户；ORM 显式携带并使用事务 RLS
	Enabled               any         //
	AllowRegistration     any         //
	TemplateId            any         //
	ConfigVersion         any         //
	SecurityVersion       any         //
	AllowedPrefixes       *gjson.Json //
	HourLimit             any         //
	DayLimit              any         //
	TenantDayLimit        any         //
	UpdatedAt             *gtime.Time //
	CodeExpireMinutes     any         // 验证码有效期（分钟）；签发时写入过期时间，修改配置使旧版本验证码失效
	MaxAttempts           any         // 单条验证码最多错误验证次数；配置版本必须一致
	ResendIntervalSeconds any         // 同一租户同一手机号两次发送的最短间隔（秒）
}
