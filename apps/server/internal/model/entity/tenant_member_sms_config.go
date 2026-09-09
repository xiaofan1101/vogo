// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberSmsConfig is the golang structure for table tenant_member_sms_config.
type TenantMemberSmsConfig struct {
	Id                    int64       `json:"id"                      orm:"id"                      description:""`                                   //
	TenantId              string      `json:"tenant_id"               orm:"tenant_id"               description:"可信租户；ORM 显式携带并使用事务 RLS"`             // 可信租户；ORM 显式携带并使用事务 RLS
	Enabled               bool        `json:"enabled"                 orm:"enabled"                 description:""`                                   //
	AllowRegistration     bool        `json:"allow_registration"      orm:"allow_registration"      description:""`                                   //
	TemplateId            int64       `json:"template_id"             orm:"template_id"             description:""`                                   //
	ConfigVersion         int64       `json:"config_version"          orm:"config_version"          description:""`                                   //
	SecurityVersion       int64       `json:"security_version"        orm:"security_version"        description:""`                                   //
	AllowedPrefixes       *gjson.Json `json:"allowed_prefixes"        orm:"allowed_prefixes"        description:""`                                   //
	HourLimit             int         `json:"hour_limit"              orm:"hour_limit"              description:""`                                   //
	DayLimit              int         `json:"day_limit"               orm:"day_limit"               description:""`                                   //
	TenantDayLimit        int         `json:"tenant_day_limit"        orm:"tenant_day_limit"        description:""`                                   //
	UpdatedAt             *gtime.Time `json:"updated_at"              orm:"updated_at"              description:""`                                   //
	CodeExpireMinutes     int         `json:"code_expire_minutes"     orm:"code_expire_minutes"     description:"验证码有效期（分钟）；签发时写入过期时间，修改配置使旧版本验证码失效"` // 验证码有效期（分钟）；签发时写入过期时间，修改配置使旧版本验证码失效
	MaxAttempts           int         `json:"max_attempts"            orm:"max_attempts"            description:"单条验证码最多错误验证次数；配置版本必须一致"`             // 单条验证码最多错误验证次数；配置版本必须一致
	ResendIntervalSeconds int         `json:"resend_interval_seconds" orm:"resend_interval_seconds" description:"同一租户同一手机号两次发送的最短间隔（秒）"`              // 同一租户同一手机号两次发送的最短间隔（秒）
}
