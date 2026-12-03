package model

// 租户在「我的套餐」查看本租户的套餐、到期和订单，并申请续费。租户 ID 一律取登录上下文。

// 租户生命周期：在 tenant.status 基础上细分出「即将到期」，页面按它显示状态标签。
const (
	TenantLifecycleActive   = "active"   // 正常
	TenantLifecycleExpiring = "expiring" // 正常，但 7 天内到期
	TenantLifecycleExpired  = "expired"  // 已过期，只读
	TenantLifecycleGrace    = "grace"    // 宽限期，只读
	TenantLifecycleDisabled = "disabled" // 已停用
)

// TenantSubscriptionModule 是套餐包含的功能模块（租户的一级菜单）。
type TenantSubscriptionModule struct {
	Name  string
	Title string
	Icon  string
}

// TenantRenewalOption 是一个可选的续费时长及服务端计算的金额。
type TenantRenewalOption struct {
	Months      int
	AmountCents int64
}

// TenantPendingRenewal 是租户当前待支付的续费申请。
type TenantPendingRenewal struct {
	OrderId     string `json:"id"`
	OrderNo     string `json:"order_no"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	Months      int    `json:"months"`
	CreatedAt   string `json:"created_at"`
}

// TenantSubscriptionOverview 是「我的套餐」页面的概要。
type TenantSubscriptionOverview struct {
	TenantId          string
	TenantName        string
	PackageId         string
	PackageName       string
	MonthlyPriceCents int64
	Currency          string
	Modules           []TenantSubscriptionModule
	Status            int
	Lifecycle         string
	ReadOnly          bool
	// ExpireAt 为空表示长期有效；RemainingDays 为 nil 表示长期有效，已过期时为 0。
	ExpireAt                  string
	RemainingDays             *int
	GraceDays                 int
	GraceEndsAt               string
	Quotas                    []TenantQuotaInfo
	RenewalOptions            []TenantRenewalOption
	PendingRenewal            *TenantPendingRenewal
	OfflinePaymentInstruction string
}

// TenantOwnOrderListInput 是租户查看本租户订单的分页条件。
type TenantOwnOrderListInput struct {
	Page     int
	PageSize int
	Status   int
}

// TenantRenewalCreateOutput 是创建续费申请的结果。
type TenantRenewalCreateOutput struct {
	OrderId     string
	OrderNo     string
	AmountCents int64
	Months      int
}
