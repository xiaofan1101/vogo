// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiApp is the golang structure of table open_api_app for DAO operations like Where/Data.
type OpenApiApp struct {
	g.Meta              `orm:"table:open_api_app, do:true"`
	Id                  any         //
	TenantId            any         //
	Name                any         //
	Description         any         //
	OwnerType           any         // 应用类型：tenant 自有应用，developer 开发者应用
	DeveloperId         any         // 所属开发者，同租户强引用；自有应用为 0
	Status              any         // pending 待审批、active 已启用、disabled 已停用、rejected 已驳回
	ApiCodes            *gjson.Json // 授权的接口代码数组
	ConfigAppId         any         // 同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问
	ConfigEnvironmentId any         // 同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问
	NamespaceScopes     *gjson.Json // 配置命名空间访问策略白名单
	JobId               any         // 同租户任务权限引用；0 表示未配置，失效或失联拒绝执行
	IpAllowlist         *gjson.Json // 来源 IP 白名单（地址或 CIDR），为空不限，最多 50 条
	IpAllowlistRequired any         // 管理员要求必须设 IP 白名单
	RateLimitPerMinute  any         // 每分钟调用额度，1–6000
	DailyQuota          any         // 每个 UTC 自然日的调用配额，0 不限
	PendingApiCodes     *gjson.Json // 待审批的申请接口；非空表示有待审批的应用申请或授权申请
	PendingReason       any         // 申请理由
	PendingAt           *gtime.Time //
	ReviewRemark        any         // 最近一次审批意见；驳回时必填
	ReviewedBy          any         // 最近一次审批人弱引用
	ReviewedAt          *gtime.Time //
	ContactEmail        any         // 自有应用的负责人邮箱，接收 Token 到期提醒
	LastUsedAt          *gtime.Time //
	Remark              any         //
	CreatedBy           any         // 操作人弱引用；开发者创建时为 0
	UpdatedBy           any         // 最后操作的管理员弱引用；开发者修改时为 0
	CreatedAt           *gtime.Time //
	UpdatedAt           *gtime.Time //
}
