package model

import "github.com/gogf/gf/v2/os/gtime"

// TenantListInput 租户列表查询参数。
type TenantListInput struct {
	Page        int    `json:"page"`
	PageSize    int    `json:"pageSize"`
	Name        string `json:"name"`
	Id          string `json:"id"`
	PackageId   string `json:"packageId"`
	Status      int    `json:"status"`
	ContactName string `json:"contactName"`
}

type TenantListOutput struct {
	Items []TenantItem
	Total int
	// PlatformMaintenance 是平台整体维护的状态，不在维护中时为 nil。
	PlatformMaintenance *PlatformMaintenanceInfo
}

// PlatformMaintenanceInfo 是平台整体维护：进入维护的时间和设维护的人。
type PlatformMaintenanceInfo struct {
	StartedAt     *gtime.Time
	StartedByName string
}

type TenantItem struct {
	AuditInfo
	Id           string      `json:"id"`
	Name         string      `json:"name"`
	PackageId    string      `json:"package_id"`
	PackageName  string      `json:"package_name"`
	ContactName  string      `json:"contact_name"`
	ContactPhone string      `json:"contact_phone"`
	Domain       string      `json:"domain"`
	ExpireAt     *gtime.Time `json:"expire_at"`
	Status       int         `json:"status"`
	// 维护状态（维护期间只能看、不能改）：Maintenance 是平台给这个租户单独设了维护，后两项是进入维护的时间和设维护的人。
	Maintenance              bool        `json:"maintenance"`
	MaintenanceStartedAt     *gtime.Time `json:"maintenance_started_at"`
	MaintenanceStartedByName string      `json:"maintenance_started_by_name"`
	// 删除前归档的进度（见 api TenantItem.ArchiveState）：ArchiveError 是原因的编码，返回前按请求语言翻译。
	ArchiveState string `json:"archive_state"`
	ArchiveError string `json:"archive_error"`
	// TaskRunning 是有排队或进行中的备份、归档或恢复。
	TaskRunning bool `json:"task_running"`
}

type TenantDetailOutput struct {
	Id           string      `json:"id"`
	Name         string      `json:"name"`
	PackageId    string      `json:"package_id"`
	PackageName  string      `json:"package_name"`
	ContactName  string      `json:"contact_name"`
	ContactPhone string      `json:"contact_phone"`
	ContactEmail string      `json:"contact_email"`
	Domain       string      `json:"domain"`
	ExpireAt     *gtime.Time `json:"expire_at"`
	GraceDays    int         `json:"grace_days"`
	Status       int         `json:"status"`
	Remark       string      `json:"remark"`
	CreatedAt    *gtime.Time `json:"created_at"`
	Quotas       []TenantQuotaInfo
}

type TenantQuotaInfo struct {
	Key          string
	PackageValue int64
	OverrideVal  *int64
	CurrentUsage int64
	Limit        int64
	Percent      int
	WarnLevel    string
}

type TenantPublicConfigInput struct {
	TenantId string `json:"tenantId"`
	Host     string `json:"host"`
}

type TenantPublicConfigOutput struct {
	TenantId               string `json:"tenant_id"`
	Name                   string `json:"name"`
	SystemName             string `json:"system_name"`
	Domain                 string `json:"domain"`
	Logo                   string `json:"logo"`
	AdminEntryEnabled      bool
	DefaultHomePath        string
	RememberAccountEnabled bool
	// LoginCaptchaRequired 表示后台登录每次都要图形验证码，登录页一打开就显示验证码。
	LoginCaptchaRequired bool
	Template             string
	// DeveloperPortal 是租户是否开启了开发者中心（openApi.developerPortal.enabled）。
	DeveloperPortal   bool
	LogoDark          string
	Favicon           string
	PrimaryColor      string
	DefaultAppearance string
	LoginSlogan       string
	LoginImage        string
	CopyrightOwner    string
	ICP               string
	ServicePhone      string
	ServiceEmail      string
	// Partial 表示部分设置没读到、用了默认值，这样的结果不能缓存。
	Partial bool `json:"-"`
}

type TenantCreateInput struct {
	Name         string `json:"name"`
	PackageId    string `json:"packageId"`
	ContactName  string `json:"contactName"`
	ContactPhone string `json:"contactPhone"`
	ContactEmail string `json:"contactEmail"`
	Domain       string `json:"domain"`
	ExpireAt     string `json:"expireAt"`
	GraceDays    int    `json:"graceDays"`
	Status       int    `json:"status"`
	Remark       string `json:"remark"`
	// Quotas 是新增时一起设置的配额覆盖值（只在新增时使用，编辑时配额走 QuotaUpdate）；Value 为空表示用默认值。
	Quotas []TenantQuotaParam `json:"quotas"`
	// Reprovision 用数据已清除的租户的原租户号重新开通一个全新的租户。
	Reprovision bool `json:"reprovision"`
}

type TenantUpdateInput struct {
	// Id 指定要修改的租户，重新开通时使用已清除租户的原租户号。
	Id string `json:"id"`
	TenantCreateInput
}

// TenantWriteOutput 是新增或编辑租户的结果。新增只把租户排进后台创建（Provisioning 为 true），管理员初始密码
// 只在这里返回一次；编辑时三项都为空。
type TenantWriteOutput struct {
	Id            string
	AdminPassword string
	Provisioning  bool
}

// TenantProvisionItem 是一个创建中或创建失败的租户。State 是 pending、running 或 failed；Error 是按查看人语言
// 显示的最近一次失败原因，没有失败过时为空。
type TenantProvisionItem struct {
	Id        string
	Name      string
	State     string
	Error     string
	CreatedAt *gtime.Time
}

type TenantProvisionListOutput struct {
	Items []TenantProvisionItem
}

// TenantPurgedListInput 数据已清除的租户列表查询参数；Keyword 按租户号或名称搜。
type TenantPurgedListInput struct {
	Page     int
	PageSize int
	Keyword  string
}

// TenantPurgedItem 是一个数据已清除的租户；ArchivedAt 是删除前归档完成的时间，也就是删除的时间。
type TenantPurgedItem struct {
	Id         string      `json:"id"`
	Name       string      `json:"name"`
	ArchivedAt *gtime.Time `json:"archived_at"`
}

type TenantPurgedListOutput struct {
	Items []TenantPurgedItem
	Total int
}

type TenantQuotaUpdateInput struct {
	TenantId string             `json:"tenantId"`
	Quotas   []TenantQuotaParam `json:"quotas"`
}

type TenantQuotaParam struct {
	Key   string `json:"key"`
	Value *int64 `json:"value"`
}

type TenantStatsOutput struct {
	UserCount    int64
	StorageUsage int64
}

type TenantRenewInput struct {
	Id       string `json:"id"`
	ExpireAt string `json:"expire_at"`
	Remark   string `json:"remark"`
}

type TenantRenewOutput struct {
	ExpireAt string
}

type TenantRenewRecordListInput struct {
	TenantId string `json:"tenantId"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
}

type TenantRenewRecordListOutput struct {
	Items []TenantRenewRecordItem
	Total int
}

type TenantRenewRecordItem struct {
	Id           string `json:"id"`
	TenantId     string `json:"tenant_id"`
	Source       string `json:"source"`
	OrderNo      string `json:"order_no"`
	OldExpireAt  string `json:"old_expire_at"`
	NewExpireAt  string `json:"new_expire_at"`
	OperatorId   int64  `json:"operator_id"`
	OperatorName string `json:"operator_name"`
	Remark       string `json:"remark"`
	CreatedAt    string `json:"created_at"`
}

type TenantPackageListInput struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	Status   int    `json:"status"`
}

type TenantPackageListOutput struct {
	Items []TenantPackageItem
	Total int
}

type TenantPackageItem struct {
	AuditInfo
	Id                string `json:"id"`
	Name              string `json:"name"`
	Code              string `json:"code"`
	MaxUsers          int    `json:"max_users"`
	MaxStorage        int64  `json:"max_storage"`
	MonthlyPriceCents int64  `json:"monthly_price_cents"`
	AllowCustomBrand  bool   `json:"allow_custom_brand"`
	Status            int    `json:"status"`
	Sort              int    `json:"sort"`
	Remark            string `json:"remark"`
	TenantCount       int    `json:"tenant_count"`
}

type TenantPackageDetailOutput struct {
	Id                string      `json:"id"`
	Name              string      `json:"name"`
	Code              string      `json:"code"`
	Version           int         `json:"version"`
	MaxUsers          int         `json:"max_users"`
	MaxStorage        int64       `json:"max_storage"`
	MonthlyPriceCents int64       `json:"monthly_price_cents"`
	AllowCustomBrand  bool        `json:"allow_custom_brand"`
	MenuIds           []int64     `json:"menu_ids"`
	Status            int         `json:"status"`
	Sort              int         `json:"sort"`
	Remark            string      `json:"remark"`
	CreatedAt         *gtime.Time `json:"created_at"`
}

type TenantPackageCreateInput struct {
	Name              string  `json:"name"`
	Code              string  `json:"code"`
	MaxUsers          int     `json:"maxUsers"`
	MaxStorage        int64   `json:"maxStorage"`
	MonthlyPriceCents int64   `json:"monthlyPriceCents"`
	AllowCustomBrand  bool    `json:"allowCustomBrand"`
	MenuIds           []int64 `json:"menuIds"`
	Status            int     `json:"status"`
	Sort              *int    `json:"sort"`
	Remark            string  `json:"remark"`
}

type TenantPackageUpdateInput struct {
	Id string `json:"id"`
	TenantPackageCreateInput
}

type TenantPackageSyncPreviewOutput struct {
	PackageId      string
	PackageVersion int
	TenantCount    int
	MenuCount      int
	MenuIds        []int64
}

type TenantPackageSyncInput struct {
	Id            string `json:"id"`
	RemoveMissing bool   `json:"removeMissing"`
}

type TenantPackageSyncOutput struct {
	TenantCount int
}

type TenantBackupListInput struct {
	Filters  string
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	TenantId string `json:"tenantId"`
	Status   string `json:"status"`
	Type     string `json:"type"`
}

type TenantBackupListOutput struct {
	Items []TenantBackupItem
	Total int
}

type TenantBackupItem struct {
	Id            string `json:"id"`
	TenantId      string `json:"tenant_id"`
	TenantName    string `json:"tenant_name"`
	Type          string `json:"type"`
	Status        string `json:"status"`
	Driver        string `json:"driver"`
	FileName      string `json:"file_name"`
	Size          int64  `json:"size"`
	Error         string `json:"error"`
	Remark        string `json:"remark"`
	CreatedBy     int64  `json:"created_by"`
	CreatedAt     string `json:"created_at"`
	Attempts      int    `json:"attempts"`
	StartedAt     string `json:"started_at"`
	FinishedAt    string `json:"finished_at"`
	NextAttemptAt string `json:"next_attempt_at"`
	// Restorable 是租户这一侧能不能恢复这份备份：租户的数据已清除、正在清除，或者租户号重新开通过、备份是之前那个租户的，
	// 都只能下载。备份本身没有成功完成另看 Status。
	Restorable bool `json:"restorable"`
}

type TenantBackupExportInput struct {
	TenantId string `json:"tenantId"`
	Remark   string `json:"remark"`
}

type TenantBackupExportOutput struct {
	Id     string
	Size   int64
	Status string
}

type TenantBackupRestoreInput struct {
	Id string `json:"id"`
}

// TenantBackupRestoreOutput 是登记的恢复回原租户任务（见 TenantRestoreItem）。
type TenantBackupRestoreOutput struct {
	Id       string
	TenantId string
	Status   string
}

type TenantBackupDownloadOutput struct {
	Path     string
	Url      string
	FileName string
}
