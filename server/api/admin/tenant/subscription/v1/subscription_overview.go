package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// OverviewReq 我的套餐概要请求
type OverviewReq struct {
	g.Meta `path:"/overview" method:"get" tags:"我的套餐" summary:"查看本租户的套餐、到期和配额"`
}

// OverviewRes 我的套餐概要响应
type OverviewRes struct {
	TenantId          string          `json:"tenantId"`
	TenantName        string          `json:"tenantName"`
	PackageId         string          `json:"packageId"`
	PackageName       string          `json:"packageName"`
	MonthlyPriceCents int64           `json:"monthlyPriceCents"`
	Currency          string          `json:"currency"`
	Modules           []Module        `json:"modules"`
	Status            int             `json:"status" dc:"租户状态：1 正常 2 停用 3 已过期（到期后的宽限期内也是这个状态）"`
	Lifecycle         string          `json:"lifecycle" dc:"active 正常、expiring 即将到期（7 天内）、expired 已过期（只读）、disabled 已停用"`
	ReadOnly          bool            `json:"readOnly" dc:"已过期（含宽限期内）只读，只能查看和申请续费"`
	ExpireAt          string          `json:"expireAt" dc:"到期时间（UTC，RFC3339），空表示长期有效"`
	RemainingDays     *int            `json:"remainingDays" dc:"剩余天数，向上取整；长期有效时为 null，已过期为 0"`
	GraceDays         int             `json:"graceDays"`
	GraceEndsAt       string          `json:"graceEndsAt" dc:"宽限期结束时间（到期时间加宽限天数，过后停用），只在已过期时返回"`
	Quotas            []Quota         `json:"quotas"`
	RenewalOptions    []RenewalOption `json:"renewalOptions" dc:"可选续费时长和服务端计算的金额；没有套餐时为空"`
	PendingRenewal    *PendingRenewal `json:"pendingRenewal" dc:"待支付的续费申请，没有时为 null"`
	OfflinePayment    string          `json:"offlinePaymentInstruction" dc:"平台填写的线下收款说明（纯文本）"`
}
