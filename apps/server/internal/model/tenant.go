package model

// TenantListInput 租户列表查询参数。
type TenantListInput struct {
	Page        int    `json:"page"`
	PageSize    int    `json:"pageSize"`
	Name        string `json:"name"`
	Id          string `json:"id"`
	PackageId   string `json:"packageId"`
	Status      int    `json:"status"`
	SchemaMode  string `json:"schemaMode"`
	ContactName string `json:"contactName"`
}

type TenantListOutput struct {
	Items []TenantItem
	Total int
}

type TenantItem struct {
	AuditInfo
	Id           string `json:"id"`
	Name         string `json:"name"`
	PackageId    string `json:"package_id"`
	PackageName  string `json:"package_name"`
	SchemaMode   string `json:"schema_mode"`
	ContactName  string `json:"contact_name"`
	ContactPhone string `json:"contact_phone"`
	Domain       string `json:"domain"`
	ExpireAt     string `json:"expire_at"`
	Status       int    `json:"status"`
	Sort         int    `json:"sort"`
}

type TenantDetailOutput struct {
	Id           string                 `json:"id"`
	Name         string                 `json:"name"`
	PackageId    string                 `json:"package_id"`
	PackageName  string                 `json:"package_name"`
	SchemaMode   string                 `json:"schema_mode"`
	SchemaName   string                 `json:"schema_name"`
	ContactName  string                 `json:"contact_name"`
	ContactPhone string                 `json:"contact_phone"`
	ContactEmail string                 `json:"contact_email"`
	Domain       string                 `json:"domain"`
	Logo         string                 `json:"logo"`
	Theme        map[string]interface{} `json:"theme"`
	ExpireAt     string                 `json:"expire_at"`
	GraceDays    int                    `json:"grace_days"`
	Status       int                    `json:"status"`
	Sort         int                    `json:"sort"`
	Remark       string                 `json:"remark"`
	CreatedAt    string                 `json:"created_at"`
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
	TenantId               string                 `json:"tenant_id"`
	Name                   string                 `json:"name"`
	SystemName             string                 `json:"system_name"`
	Domain                 string                 `json:"domain"`
	Logo                   string                 `json:"logo"`
	Theme                  map[string]interface{} `json:"theme"`
	AdminEntryEnabled      bool
	DefaultHomePath        string
	RememberAccountEnabled bool
	MaintenanceEnabled     bool
	MaintenanceMessage     string
	Template               string
	BrandColor             string
}

type TenantEditInput struct {
	Id           string                 `json:"id"`
	Name         string                 `json:"name"`
	PackageId    string                 `json:"packageId"`
	SchemaMode   string                 `json:"schemaMode"`
	ContactName  string                 `json:"contactName"`
	ContactPhone string                 `json:"contactPhone"`
	ContactEmail string                 `json:"contactEmail"`
	Domain       string                 `json:"domain"`
	Logo         string                 `json:"logo"`
	Theme        map[string]interface{} `json:"theme"`
	ExpireAt     string                 `json:"expireAt"`
	GraceDays    int                    `json:"graceDays"`
	Status       int                    `json:"status"`
	Sort         int                    `json:"sort"`
	Remark       string                 `json:"remark"`
}

type TenantEditOutput struct {
	Id            string
	AdminPassword string
}

type TenantQuotaEditInput struct {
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
	Id     string `json:"id"`
	Months int    `json:"months"`
	Remark string `json:"remark"`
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
	Id          string `json:"id"`
	TenantId    string `json:"tenant_id"`
	Months      int    `json:"months"`
	OldExpireAt string `json:"old_expire_at"`
	NewExpireAt string `json:"new_expire_at"`
	OperatorId  int64  `json:"operator_id"`
	Remark      string `json:"remark"`
	CreatedAt   string `json:"created_at"`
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
	Id                string  `json:"id"`
	Name              string  `json:"name"`
	Code              string  `json:"code"`
	Version           int     `json:"version"`
	MaxUsers          int     `json:"max_users"`
	MaxStorage        int64   `json:"max_storage"`
	MonthlyPriceCents int64   `json:"monthly_price_cents"`
	AllowCustomBrand  bool    `json:"allow_custom_brand"`
	MenuIds           []int64 `json:"menu_ids"`
	Status            int     `json:"status"`
	Sort              int     `json:"sort"`
	Remark            string  `json:"remark"`
	CreatedAt         string  `json:"created_at"`
}

type TenantPackageEditInput struct {
	Id                string  `json:"id"`
	Name              string  `json:"name"`
	Code              string  `json:"code"`
	MaxUsers          int     `json:"maxUsers"`
	MaxStorage        int64   `json:"maxStorage"`
	MonthlyPriceCents int64   `json:"monthlyPriceCents"`
	AllowCustomBrand  bool    `json:"allowCustomBrand"`
	MenuIds           []int64 `json:"menuIds"`
	Status            int     `json:"status"`
	Sort              int     `json:"sort"`
	Remark            string  `json:"remark"`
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
	Type          string `json:"type"`
	Status        string `json:"status"`
	Driver        string `json:"driver"`
	Path          string `json:"path"`
	Url           string `json:"url"`
	Size          int64  `json:"size"`
	Error         string `json:"error"`
	Remark        string `json:"remark"`
	CreatedBy     int64  `json:"created_by"`
	CreatedAt     string `json:"created_at"`
	Attempts      int    `json:"attempts"`
	StartedAt     string `json:"started_at"`
	FinishedAt    string `json:"finished_at"`
	NextAttemptAt string `json:"next_attempt_at"`
}

type TenantBackupExportInput struct {
	TenantId string `json:"tenantId"`
	Remark   string `json:"remark"`
}

type TenantBackupExportOutput struct {
	Id     string
	Path   string
	Size   int64
	Status string
}

type TenantBackupRestoreInput struct {
	Id       string `json:"id"`
	TenantId string `json:"tenantId"`
	Name     string `json:"name"`
}

type TenantBackupRestoreOutput struct {
	TenantId string
}

type TenantBackupDownloadOutput struct {
	Path     string
	Url      string
	FileName string
}
