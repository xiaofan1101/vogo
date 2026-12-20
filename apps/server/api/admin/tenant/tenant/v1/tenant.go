package v1

import (
	tenantapi "vogo/api/admin/tenant"
)

// Item 租户列表项
type Item struct {
	tenantapi.AuditInfo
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

// QuotaInfo 租户配额信息
type QuotaInfo struct {
	Key          string `json:"key"`
	PackageValue int64  `json:"packageValue"`
	OverrideVal  *int64 `json:"overrideValue"`
	CurrentUsage int64  `json:"currentUsage"`
	Limit        int64  `json:"limit"`
	Percent      int    `json:"percent"`
	WarnLevel    string `json:"warnLevel"`
}

type Fields struct {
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
	Quotas []tenantapi.TenantQuotaParam `json:"quotas" v:"max-length:20#tenant.quota_items_too_many"`

	// Reprovision 只允许在修改时携带已清除租户的原租户号申请重新开通。
	Reprovision bool `json:"reprovision"`
}
