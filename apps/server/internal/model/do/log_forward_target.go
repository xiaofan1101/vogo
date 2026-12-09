// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// LogForwardTarget is the golang structure of table log_forward_target for DAO operations like Where/Data.
type LogForwardTarget struct {
	g.Meta           `orm:"table:log_forward_target, do:true"`
	Id               any         //
	TenantId         any         //
	Name             any         //
	Kind             any         // 目标类型：kafka、elasticsearch（含 OpenSearch）、splunk（HEC）、http（NDJSON）
	Enabled          any         //
	LogTypes         *gjson.Json // 外发的日志种类：operation、admin_login、member_login、cron、sms、job、runtime（运行日志只限平台目标）
	TenantScope      any         // 租户范围：own 本租户（租户目标）；platform 只发平台租户；all 全部租户；include 只发指定租户；exclude 全部租户但排除指定租户
	ScopeTenantIds   *gjson.Json // include、exclude 时的租户编号列表
	IncludeBodies    any         // 是否带请求参数、响应和变更前后
	Settings         *gjson.Json // 连接设置（不含密钥）：地址、topic、索引、认证方式等
	SecretCiphertext any         // 密码、令牌、API Key 的密文，用平台加密主密钥信封加密，绑定租户和目标编号
	Revision         any         // 外发设置版本：日志种类、租户范围、类型、名称、启停变化时加 1，用于给租户管理员发通知
	EffectiveFrom    *gtime.Time // 从这个时间之后的日志开始外发；启用、重新发送时更新
	LastSuccessAt    *gtime.Time //
	LastError        any         // 最近一次发送失败的原因（翻译编码），与 last_error_params 一起按查看人语言显示
	LastErrorParams  *gjson.Json //
	LastErrorAt      *gtime.Time //
	CreatedBy        any         //
	UpdatedBy        any         //
	CreatedAt        *gtime.Time //
	UpdatedAt        *gtime.Time //
}
