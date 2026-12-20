package model

import "github.com/gogf/gf/v2/os/gtime"

type ConfigCenterPageInput struct {
	Page     int
	PageSize int
}

type ConfigCenterAppListInput struct {
	ConfigCenterPageInput
	Keyword string
	Status  *int
}

type ConfigCenterAppItem struct {
	AuditInfo
	Id          int64
	AppId       string
	Name        string
	Owner       string
	Description string
	Status      int
}

type ConfigCenterAppListOutput struct {
	Items []ConfigCenterAppItem
	Total int
}

type ConfigCenterAppCreateInput struct {
	AppId       string
	Name        string
	Owner       string
	Description string
	Status      int
}

type ConfigCenterAppUpdateInput struct {
	Id int64
	ConfigCenterAppCreateInput
}

type ConfigCenterEnvironmentItem struct {
	Id              int64
	AppId           int64
	Code            string
	Name            string
	RequireApproval bool
	Status          int
	Sort            int
}

type ConfigCenterEnvironmentCreateInput struct {
	AppId           int64
	Code            string
	Name            string
	RequireApproval bool
	Status          int
	Sort            int
}

type ConfigCenterEnvironmentUpdateInput struct {
	Id int64
	ConfigCenterEnvironmentCreateInput
}

type ConfigCenterClusterItem struct {
	Id            int64
	EnvironmentId int64
	Code          string
	Name          string
	DataCenter    string
	Status        int
	Sort          int
}

type ConfigCenterClusterCreateInput struct {
	EnvironmentId int64
	Code          string
	Name          string
	DataCenter    string
	Status        int
	Sort          int
}

type ConfigCenterClusterUpdateInput struct {
	Id int64
	ConfigCenterClusterCreateInput
}

type ConfigCenterNamespaceItem struct {
	Id                   int64
	AppId                int64
	ClusterId            int64
	Name                 string
	Format               string
	IsPublic             bool
	CurrentReleaseId     int64
	CurrentGrayReleaseId int64
	DraftVersion         int64
	PublishedVersion     int64
	HasDraftChanges      bool
	Status               int
	Remark               string
	UpdatedAt            *gtime.Time
}

type ConfigCenterNamespaceCreateInput struct {
	ClusterId int64
	Name      string
	Format    string
	IsPublic  bool
	Status    int
	Remark    string
}

type ConfigCenterNamespaceUpdateInput struct {
	Id int64
	ConfigCenterNamespaceCreateInput
}

type ConfigCenterNamespaceLinkItem struct {
	Id                  int64
	TargetClusterId     int64
	SourceNamespaceId   int64
	NamespaceName       string
	SourceAppId         string
	SourceAppName       string
	SourceNamespaceName string
	Status              int
}

type ConfigCenterNamespaceLinkCreateInput struct {
	TargetClusterId   int64
	SourceNamespaceId int64
	NamespaceName     string
	Status            int
}

type ConfigCenterNamespaceLinkUpdateInput struct {
	Id int64
	ConfigCenterNamespaceLinkCreateInput
}

type ConfigCenterItem struct {
	AuditInfo
	Id         int64
	Key        string
	Value      string
	ValueType  string
	IsSecret   bool
	HasValue   bool
	Status     int
	Remark     string
	ChangeType string
}

type ConfigCenterItemCreateInput struct {
	NamespaceId int64
	Key         string
	Value       string
	ValueType   string
	IsSecret    bool
	KeepSecret  bool
	Status      int
	Remark      string
}

type ConfigCenterItemUpdateInput struct {
	Id int64
	ConfigCenterItemCreateInput
}

type ConfigCenterItemSyncTarget struct {
	EnvironmentId     int64
	EnvironmentCode   string
	EnvironmentName   string
	ClusterId         int64
	ClusterCode       string
	ClusterName       string
	DataCenter        string
	NamespaceId       int64
	NamespaceExists   bool
	Available         bool
	UnavailableReason string
}

type ConfigCenterItemSyncInput struct {
	SourceNamespaceId int64
	TargetClusterIds  []int64
	ItemIds           []int64
	Strategy          string
}

type ConfigCenterItemSyncOutput struct {
	TargetCount  int
	ChangedCount int
}

type ConfigCenterImportItem struct {
	Key       string
	Value     string
	ValueType string
	IsSecret  bool
	Remark    string
}

type ConfigCenterSearchInput struct {
	ConfigCenterPageInput
	Keyword string
	AppId   int64
}

type ConfigCenterSearchItem struct {
	AppId        string
	AppName      string
	Environment  string
	Cluster      string
	NamespaceId  int64
	Namespace    string
	Key          string
	Value        string
	ValueType    string
	IsSecret     bool
	LastModified string
}

type ConfigCenterSearchOutput struct {
	Items []ConfigCenterSearchItem
	Total int
}

type ConfigCenterGrayRule struct {
	IPs    []string
	Labels map[string][]string
}

type ConfigCenterReleaseItem struct {
	Id            int64
	NamespaceId   int64
	AppId         string
	AppName       string
	Environment   string
	Cluster       string
	Namespace     string
	ReleaseKey    string
	Version       int64
	Title         string
	Comment       string
	ReleaseType   string
	Status        string
	RequestedBy   int64
	RequestedName string
	ReviewedBy    int64
	ReviewedName  string
	ReviewComment string
	GrayRule      ConfigCenterGrayRule
	RequestedAt   *gtime.Time
	ReviewedAt    *gtime.Time
	PublishedAt   *gtime.Time
}

type ConfigCenterReleaseListInput struct {
	ConfigCenterPageInput
	AppId         int64
	EnvironmentId int64
	NamespaceId   int64
	Status        string
	ReleaseType   string
}

type ConfigCenterReleaseListOutput struct {
	Items []ConfigCenterReleaseItem
	Total int
}

type ConfigCenterReleaseDiffItem struct {
	Key       string
	OldValue  string
	NewValue  string
	ValueType string
	IsSecret  bool
	Change    string
}

type ConfigCenterReleaseDetailOutput struct {
	Release ConfigCenterReleaseItem
	Diff    []ConfigCenterReleaseDiffItem
}

type ConfigCenterPublishInput struct {
	NamespaceId          int64
	ExpectedDraftVersion int64
	Title                string
	Comment              string
	ReleaseType          string
	GrayRule             ConfigCenterGrayRule
}

type ConfigCenterReviewInput struct {
	ReleaseId int64
	Approve   bool
	Comment   string
}

type ConfigCenterRollbackInput struct {
	ReleaseId int64
	Title     string
	Comment   string
}

type ConfigCenterInstanceListInput struct {
	ConfigCenterPageInput
	AppId         int64
	EnvironmentId int64
	Keyword       string
}

type ConfigCenterInstanceItem struct {
	Id              int64
	AppId           int64
	AppCode         string
	EnvironmentCode string
	ClusterName     string
	DataCenter      string
	NamespaceName   string
	KeyId           string
	ClientIp        string
	Labels          map[string]string
	ReleaseKey      string
	LastSeenAt      *gtime.Time
}

type ConfigCenterInstanceListOutput struct {
	Items       []ConfigCenterInstanceItem
	Total       int
	TotalCapped bool
}

type ConfigCenterClientIdentity struct {
	ManagedAccess *OpenAPIAccess
	TenantId      string
	AppId         int64
	AppCode       string
	EnvironmentId int64
	KeyId         string
	Scopes        []string
}

type ConfigCenterClientConfigInput struct {
	PermissionCode string
	AppCode        string
	Cluster        string
	Namespace      string
	DataCenter     string
	ClientIp       string
	Labels         map[string]string
	// ReleaseKey 是查询参数 releaseKey，原样比较。
	ReleaseKey string
	// IfNoneMatch 是 controller 从 If-None-Match 头解析出的版本（去掉空白和引号），只在 ReleaseKey 为空时使用。
	IfNoneMatch string
}

type ConfigCenterClientConfigOutput struct {
	AppId         string
	Cluster       string
	NamespaceName string
	Format        string
	ReleaseKey    string
	// NotModified 表示客户端已有当前版本，controller 据此返回 304；此时不读取快照，Configurations 为空。
	NotModified    bool
	Configurations map[string]string
}

type ConfigCenterClientNotification struct {
	NamespaceName  string
	NotificationId int64
}
