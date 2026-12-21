// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiApp is the golang structure for table open_api_app.
type OpenApiApp struct {
	Id                  int64       `json:"id"                    orm:"id"                    description:""`
	TenantId            string      `json:"tenant_id"             orm:"tenant_id"             description:""`
	Name                string      `json:"name"                  orm:"name"                  description:""`
	Description         string      `json:"description"           orm:"description"           description:""`
	OwnerType           string      `json:"owner_type"            orm:"owner_type"            description:"应用类型：tenant 自有应用，developer 开发者应用"`
	DeveloperId         int64       `json:"developer_id"          orm:"developer_id"          description:"所属开发者，同租户强引用；自有应用为 0"`
	Status              string      `json:"status"                orm:"status"                description:"pending 待审批、active 已启用、disabled 已停用、rejected 已驳回"`
	ApiCodes            *gjson.Json `json:"api_codes"             orm:"api_codes"             description:"授权的接口代码数组"`
	ConfigAppId         int64       `json:"config_app_id"         orm:"config_app_id"         description:"同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问"`
	ConfigEnvironmentId int64       `json:"config_environment_id" orm:"config_environment_id" description:"同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问"`
	NamespaceScopes     *gjson.Json `json:"namespace_scopes"      orm:"namespace_scopes"      description:"配置命名空间访问策略白名单"`
	JobId               int64       `json:"job_id"                orm:"job_id"                description:"同租户任务权限引用；0 表示未配置，失效或失联拒绝执行"`
	IpAllowlist         *gjson.Json `json:"ip_allowlist"          orm:"ip_allowlist"          description:"来源 IP 白名单（地址或 CIDR），为空不限，最多 50 条"`
	IpAllowlistRequired bool        `json:"ip_allowlist_required" orm:"ip_allowlist_required" description:"管理员要求必须设 IP 白名单"`
	RateLimitPerMinute  int         `json:"rate_limit_per_minute" orm:"rate_limit_per_minute" description:"每分钟调用额度，1–6000"`
	DailyQuota          int64       `json:"daily_quota"           orm:"daily_quota"           description:"每个 UTC 自然日的调用配额，0 不限"`
	PendingApiCodes     *gjson.Json `json:"pending_api_codes"     orm:"pending_api_codes"     description:"待审批的申请接口；非空表示有待审批的应用申请或授权申请"`
	PendingReason       string      `json:"pending_reason"        orm:"pending_reason"        description:"申请理由"`
	PendingAt           *gtime.Time `json:"pending_at"            orm:"pending_at"            description:""`
	ReviewRemark        string      `json:"review_remark"         orm:"review_remark"         description:"最近一次审批意见；驳回时必填"`
	ReviewedBy          int64       `json:"reviewed_by"           orm:"reviewed_by"           description:"最近一次审批人弱引用"`
	ReviewedAt          *gtime.Time `json:"reviewed_at"           orm:"reviewed_at"           description:""`
	ContactEmail        string      `json:"contact_email"         orm:"contact_email"         description:"自有应用的负责人邮箱，接收 Token 到期提醒"`
	LastUsedAt          *gtime.Time `json:"last_used_at"          orm:"last_used_at"          description:""`
	Remark              string      `json:"remark"                orm:"remark"                description:""`
	CreatedBy           int64       `json:"created_by"            orm:"created_by"            description:"操作人弱引用；开发者创建时为 0"`
	UpdatedBy           int64       `json:"updated_by"            orm:"updated_by"            description:"最后操作的管理员弱引用；开发者修改时为 0"`
	CreatedAt           *gtime.Time `json:"created_at"            orm:"created_at"            description:""`
	UpdatedAt           *gtime.Time `json:"updated_at"            orm:"updated_at"            description:""`
}
