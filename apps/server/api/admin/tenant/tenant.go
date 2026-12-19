package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantListReq 租户列表请求
type TenantListReq struct {
	g.Meta        `path:"/list" method:"get" tags:"租户管理" summary:"获取租户列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:1000#common.page_size_too_small|common.page_size_max_1000"`
	Name          string `json:"name" v:"max-length:100#tenant.name_too_long"`
	Id            string `json:"id" v:"max-length:32#common.tenant_id_too_long"`
	PackageId     string `json:"packageId" v:"max-length:32#tenant.package_id_too_long"`
	Status        int    `json:"status"`
	ContactName   string `json:"contactName" v:"max-length:50#tenant.contact_name_too_long"`
}

// TenantListRes 租户列表响应
type TenantListRes struct {
	Items []TenantItem `json:"items"`
	Total int          `json:"total"`
	// PlatformMaintenance 为 true 时平台整体维护中：平台租户以外的全部租户只能看、不能改；后两项是进入维护的时间和设维护的人。
	PlatformMaintenance              bool   `json:"platformMaintenance"`
	PlatformMaintenanceStartedAt     string `json:"platformMaintenanceStartedAt"`
	PlatformMaintenanceStartedByName string `json:"platformMaintenanceStartedByName"`
}

// TenantItem 租户列表项
type TenantItem struct {
	AuditInfo
	Id           string `json:"id"`
	Name         string `json:"name"`
	PackageId    string `json:"packageId"`
	PackageName  string `json:"packageName"`
	ContactName  string `json:"contactName"`
	ContactPhone string `json:"contactPhone"`
	Domain       string `json:"domain"`
	ExpireAt     string `json:"expireAt"`
	Status       int    `json:"status"`
	// Maintenance 为 true 时平台给这个租户单独设了维护（只能看、不能改；归档、删除只认这种维护）；后两项是进入维护的时间和设维护的人。
	Maintenance              bool   `json:"maintenance"`
	MaintenanceStartedAt     string `json:"maintenanceStartedAt"`
	MaintenanceStartedByName string `json:"maintenanceStartedByName"`
	// ArchiveState 是这次维护开始之后最近一次删除前归档：空表示还没有归档；archiving 排队或进行中；ready 已完成，可以删除；
	// failed 失败，ArchiveError 是原因（按请求语言），可以重新归档。
	ArchiveState string `json:"archiveState"`
	ArchiveError string `json:"archiveError"`
	// TaskRunning 为 true 时有排队或进行中的备份、归档或恢复：这时不能解除维护、不能删除。
	TaskRunning bool `json:"taskRunning"`
}

// TenantDetailReq 租户详情请求
type TenantDetailReq struct {
	g.Meta `path:"/detail" method:"get" tags:"租户管理" summary:"获取租户详情"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// TenantDetailRes 租户详情响应
type TenantDetailRes struct {
	Id           string `json:"id"`
	Name         string `json:"name"`
	PackageId    string `json:"packageId"`
	PackageName  string `json:"packageName"`
	ContactName  string `json:"contactName"`
	ContactPhone string `json:"contactPhone"`
	ContactEmail string `json:"contactEmail"`
	Domain       string `json:"domain"`
	ExpireAt     string `json:"expireAt"`
	GraceDays    int    `json:"graceDays"`
	Status       int    `json:"status"`
	Remark       string `json:"remark"`
	CreatedAt    string `json:"createdAt"`
	// 配额信息
	Quotas []TenantQuotaInfo `json:"quotas"`
}

// TenantQuotaInfo 租户配额信息
type TenantQuotaInfo struct {
	Key          string `json:"key"`
	PackageValue int64  `json:"packageValue"`
	OverrideVal  *int64 `json:"overrideValue"`
	CurrentUsage int64  `json:"currentUsage"`
	Limit        int64  `json:"limit"`
	Percent      int    `json:"percent"`
	WarnLevel    string `json:"warnLevel"`
}

// TenantEditReq 租户编辑请求（创建/更新）
// 创建时不传 Id，租户号由系统生成（10 位小写字母和数字）；更新时 Id 必须为已存在、没删除的租户号，传了不存在的
// 租户号报「租户不存在」，不会用它新建。重新开通时 Id 是数据已清除的租户的原租户号。
// 到期时间、状态和配额只在创建时使用：更新时到期走续费接口、状态走改状态接口、配额走配额接口。平台租户 default 没有套餐。
type TenantEditReq struct {
	g.Meta       `path:"/edit" method:"post" tags:"租户管理" summary:"创建或更新租户"`
	Id           string `json:"id" v:"max-length:32#common.tenant_id_too_long" dc:"更新、重新开通时的租户号；创建时不传，由系统生成"`
	Name         string `json:"name" v:"required|max-length:100#tenant.name_required|tenant.name_too_long"`
	PackageId    string `json:"packageId" v:"max-length:32#tenant.package_id_too_long"`
	ContactName  string `json:"contactName" v:"required|max-length:50#tenant.contact_name_required|tenant.contact_name_too_long"`
	ContactPhone string `json:"contactPhone" v:"max-length:20#tenant.contact_phone_too_long"`
	ContactEmail string `json:"contactEmail" v:"max-length:100#tenant.contact_email_too_long"`
	Domain       string `json:"domain" v:"max-length:200#tenant.domain_too_long"`
	ExpireAt     string `json:"expireAt" v:"max-length:40#tenant.expire_at_invalid"`
	GraceDays    int    `json:"graceDays" d:"7" v:"between:0,365#tenant.grace_days_out_of_range"`
	Status       int    `json:"status" d:"1"`
	Remark       string `json:"remark" v:"max-length:500#common.remark_too_long"`
	// Quotas 是新增时一起设置的配额覆盖值，字段和校验同配额接口；带了值时要有调整配额的权限（tenant:quota）。
	Quotas []TenantQuotaParam `json:"quotas" v:"max-length:20#tenant.quota_items_too_many"`
	// Reprovision 用数据已清除的租户的原租户号重新开通一个全新的租户（Id 必须是这样的租户），其余字段照新增填写；不带任何旧数据。
	Reprovision bool `json:"reprovision"`
}

// TenantEditRes 租户编辑响应。新增只把租户排进后台创建：返回租户号、只显示这一次的管理员初始密码和
// provisioning=true，建好后租户才出现在租户列表里；编辑时三项都不返回。
type TenantEditRes struct {
	Id            string `json:"id,omitempty"`
	AdminPassword string `json:"adminPassword,omitempty"`
	Provisioning  bool   `json:"provisioning,omitempty"`
}

// TenantDeleteReq 租户删除请求：只能删除单独设了维护、并且这次维护开始之后归档完成的租户，删除立即执行。

// TenantArchiveReq 删除前归档请求：租户要单独设了维护。接口只排归档就返回，后台备份任务做完后才能删除。
type TenantArchiveReq struct {
	g.Meta `path:"/archive" method:"post" tags:"租户管理" summary:"删除前归档" transaction:"service"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// TenantArchiveRes 删除前归档响应：归档记录的编号
type TenantArchiveRes struct {
	BackupId string `json:"backupId"`
}

// TenantPlatformMaintenanceReq 平台整体进入维护（Maintenance 为 true）或解除：平台租户以外的全部租户只能看、不能改。
type TenantPlatformMaintenanceReq struct {
	g.Meta      `path:"/platform-maintenance" method:"post" tags:"租户管理" summary:"平台整体维护或解除" transaction:"service"`
	Maintenance bool `json:"maintenance"`
}

// TenantPlatformMaintenanceRes 平台整体维护或解除响应
type TenantPlatformMaintenanceRes struct{}
type TenantDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"租户管理" summary:"删除租户" transaction:"service"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:0,32#tenant.delete_selection_required|common.batch_limit||common.tenant_id_too_long"`
}

// TenantDeleteRes 租户删除响应
type TenantDeleteRes struct{}

// TenantMaintenanceReq 把租户设为维护（Maintenance 为 true）或解除手动维护（false）：维护期间租户只能看、不能改；只有维护中的租户能删除。
type TenantMaintenanceReq struct {
	g.Meta      `path:"/maintenance" method:"post" tags:"租户管理" summary:"设为维护或解除维护" transaction:"service"`
	Id          string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	Maintenance bool   `json:"maintenance"`
}

// TenantMaintenanceRes 设为维护或解除维护响应
type TenantMaintenanceRes struct{}

// TenantStatusReq 租户状态修改请求
type TenantStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"租户管理" summary:"修改租户状态"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	Status int    `json:"status" v:"required|in:1,2,3,4#common.status_required|common.status_invalid"`
}

// TenantStatusRes 租户状态修改响应
type TenantStatusRes struct{}

type TenantBatchStatusReq struct {
	g.Meta `path:"/batch-status" method:"post" tags:"租户管理" summary:"批量启停未过期的普通租户"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:1,32#common.batch_ids_required|common.batch_limit||common.batch_id_invalid"`
	Status int      `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}
type TenantBatchStatusRes struct{}

// TenantQuotaEditReq 租户配额覆盖请求
type TenantQuotaEditReq struct {
	g.Meta   `path:"/quota" method:"post" tags:"租户管理" summary:"更新租户配额覆盖"`
	TenantId string             `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	Quotas   []TenantQuotaParam `json:"quotas" v:"max-length:20#tenant.quota_items_too_many"`
}

// TenantQuotaParam 配额参数
type TenantQuotaParam struct {
	Key   string `json:"key" v:"max-length:50#tenant.quota_key_too_long"`
	Value *int64 `json:"value"` // nil 表示删除覆盖，使用套餐默认值
}

// TenantQuotaEditRes 租户配额覆盖响应
type TenantQuotaEditRes struct{}

// TenantStatsReq 租户统计请求
type TenantStatsReq struct {
	g.Meta `path:"/stats" method:"get" tags:"租户管理" summary:"获取租户统计"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// TenantStatsRes 租户统计响应
type TenantStatsRes struct {
	UserCount    int64 `json:"userCount"`
	StorageUsage int64 `json:"storageUsage"`
}

// TenantRenewReq 租户续费请求：直接给续费后的到期时间，要晚于当前到期时间（已过期或长期有效的晚于现在），
// 最多续到起算时刻 10 年后的当天。
type TenantRenewReq struct {
	g.Meta   `path:"/renew" method:"post" tags:"租户管理" summary:"租户续费"`
	Id       string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	ExpireAt string `json:"expireAt" v:"required|max-length:40#tenant.renew_expire_at_required|tenant.expire_at_invalid" dc:"续费后的到期时间，带 Z 或时区偏移的 RFC 3339"`
	Remark   string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// TenantRenewRes 租户续费响应
type TenantRenewRes struct {
	ExpireAt string `json:"expireAt"`
}

// TenantRenewRecordListReq 续费记录列表请求
type TenantRenewRecordListReq struct {
	g.Meta   `path:"/renew-records" method:"get" tags:"租户管理" summary:"获取租户续费记录"`
	TenantId string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

// TenantRenewRecordListRes 续费记录列表响应
type TenantRenewRecordListRes struct {
	Items []TenantRenewRecordItem `json:"items"`
	Total int                     `json:"total"`
}

// TenantRenewRecordItem 续费记录项
type TenantRenewRecordItem struct {
	Id           string `json:"id"`
	TenantId     string `json:"tenantId"`
	Source       string `json:"source" dc:"platform 平台续费、order 续费订单付款"`
	OrderNo      string `json:"orderNo" dc:"付款续费的订单号，平台续费为空"`
	OldExpireAt  string `json:"oldExpireAt" dc:"续费前的到期时间，空表示原来长期有效"`
	NewExpireAt  string `json:"newExpireAt"`
	OperatorId   int64  `json:"operatorId,string"`
	OperatorName string `json:"operatorName" dc:"操作人显示名：姓名 (账号)，没有姓名时是账号；支付回调自动续费没有操作人"`
	Remark       string `json:"remark"`
	CreatedAt    string `json:"createdAt"`
}
