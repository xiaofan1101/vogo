// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// LogForwardTarget is the golang structure for table log_forward_target.
type LogForwardTarget struct {
	Id               int64       `json:"id"                orm:"id"                description:""`
	TenantId         string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	Name             string      `json:"name"              orm:"name"              description:""`
	Kind             string      `json:"kind"              orm:"kind"              description:"目标类型：kafka、elasticsearch（含 OpenSearch）、splunk（HEC）、http（NDJSON）"`
	Enabled          bool        `json:"enabled"           orm:"enabled"           description:""`
	LogTypes         *gjson.Json `json:"log_types"         orm:"log_types"         description:"外发的日志种类：operation、admin_login、member_login、cron、sms、job、runtime（运行日志只限平台目标）"`
	TenantScope      string      `json:"tenant_scope"      orm:"tenant_scope"      description:"租户范围：own 本租户（租户目标）；platform 只发平台租户；all 全部租户；include 只发指定租户；exclude 全部租户但排除指定租户"`
	ScopeTenantIds   *gjson.Json `json:"scope_tenant_ids"  orm:"scope_tenant_ids"  description:"include、exclude 时的租户编号列表"`
	IncludeBodies    bool        `json:"include_bodies"    orm:"include_bodies"    description:"是否带请求参数、响应和变更前后"`
	Settings         *gjson.Json `json:"settings"          orm:"settings"          description:"连接设置（不含密钥）：地址、topic、索引、认证方式等"`
	SecretCiphertext string      `json:"secret_ciphertext" orm:"secret_ciphertext" description:"密码、令牌、API Key 的密文，用任务中心配置根密钥加密，绑定租户和目标编号"`
	Revision         int         `json:"revision"          orm:"revision"          description:"外发设置版本：日志种类、租户范围、类型、名称、启停变化时加 1，用于给租户管理员发通知"`
	EffectiveFrom    *gtime.Time `json:"effective_from"    orm:"effective_from"    description:"从这个时间之后的日志开始外发；启用、重新发送时更新"`
	LastSuccessAt    *gtime.Time `json:"last_success_at"   orm:"last_success_at"   description:""`
	LastError        string      `json:"last_error"        orm:"last_error"        description:"最近一次发送失败的原因（翻译编码），与 last_error_params 一起按查看人语言显示"`
	LastErrorParams  *gjson.Json `json:"last_error_params" orm:"last_error_params" description:""`
	LastErrorAt      *gtime.Time `json:"last_error_at"     orm:"last_error_at"     description:""`
	CreatedBy        int64       `json:"created_by"        orm:"created_by"        description:""`
	UpdatedBy        int64       `json:"updated_by"        orm:"updated_by"        description:""`
	CreatedAt        *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
	UpdatedAt        *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
}
