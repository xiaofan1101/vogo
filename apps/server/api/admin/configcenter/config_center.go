package configcenter

import "github.com/gogf/gf/v2/frame/g"

type IdRes struct {
	Id int64 `json:"id,string"`
}

type EmptyRes struct{}

type AppItem struct {
	AuditInfo
	Id          int64  `json:"id,string"`
	AppId       string `json:"appId"`
	Name        string `json:"name"`
	Owner       string `json:"owner"`
	Description string `json:"description"`
	Status      int    `json:"status"`
}

type AppListReq struct {
	g.Meta   `path:"/apps" method:"get" tags:"配置中心" summary:"配置应用列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:200"`
	Keyword  string `json:"keyword"`
	Status   *int   `json:"status"`
}

type AppListRes struct {
	Items []AppItem `json:"items"`
	Total int       `json:"total"`
}

type AppSaveReq struct {
	g.Meta      `path:"/apps/save" method:"post" tags:"配置中心" summary:"保存配置应用"`
	Id          int64  `json:"id"`
	AppId       string `json:"appId" v:"required#应用编码不能为空"`
	Name        string `json:"name" v:"required#应用名称不能为空"`
	Owner       string `json:"owner"`
	Description string `json:"description"`
	Status      int    `json:"status" d:"1"`
}

type AppSaveRes = IdRes

type AppDeleteReq struct {
	g.Meta `path:"/apps/delete" method:"post" tags:"配置中心" summary:"删除配置应用"`
	Ids    []int64 `json:"ids" v:"required#请选择配置应用"`
}

type AppDeleteRes = EmptyRes

type AppStatusReq struct {
	g.Meta `path:"/apps/status" method:"post" tags:"配置中心" summary:"修改配置应用状态"`
	Ids    []int64 `json:"ids" v:"required#请选择配置应用"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

type AppStatusRes = EmptyRes

type EnvironmentItem struct {
	Id              int64  `json:"id,string"`
	AppId           int64  `json:"appId,string"`
	Code            string `json:"code"`
	Name            string `json:"name"`
	RequireApproval bool   `json:"requireApproval"`
	Status          int    `json:"status"`
	Sort            int    `json:"sort"`
}

type EnvironmentListReq struct {
	g.Meta `path:"/environments" method:"get" tags:"配置中心" summary:"应用环境列表"`
	AppId  int64 `json:"appId" v:"required#应用 ID 不能为空"`
}

type EnvironmentListRes struct {
	Items []EnvironmentItem `json:"items"`
}

type EnvironmentSaveReq struct {
	g.Meta          `path:"/environments/save" method:"post" tags:"配置中心" summary:"保存应用环境"`
	Id              int64  `json:"id"`
	AppId           int64  `json:"appId" v:"required#应用 ID 不能为空"`
	Code            string `json:"code" v:"required#环境编码不能为空"`
	Name            string `json:"name" v:"required#环境名称不能为空"`
	RequireApproval bool   `json:"requireApproval"`
	Status          int    `json:"status" d:"1"`
	Sort            int    `json:"sort"`
}

type EnvironmentSaveRes = IdRes

type EnvironmentDeleteReq struct {
	g.Meta `path:"/environments/delete" method:"post" tags:"配置中心" summary:"删除应用环境"`
	Id     int64 `json:"id" v:"required#环境 ID 不能为空"`
}

type EnvironmentDeleteRes = EmptyRes

type ClusterItem struct {
	Id            int64  `json:"id,string"`
	EnvironmentId int64  `json:"environmentId,string"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	DataCenter    string `json:"dataCenter"`
	Status        int    `json:"status"`
	Sort          int    `json:"sort"`
}

type ClusterListReq struct {
	g.Meta        `path:"/clusters" method:"get" tags:"配置中心" summary:"环境集群列表"`
	EnvironmentId int64 `json:"environmentId" v:"required#环境 ID 不能为空"`
}

type ClusterListRes struct {
	Items []ClusterItem `json:"items"`
}

type ClusterSaveReq struct {
	g.Meta        `path:"/clusters/save" method:"post" tags:"配置中心" summary:"保存环境集群"`
	Id            int64  `json:"id"`
	EnvironmentId int64  `json:"environmentId" v:"required#环境 ID 不能为空"`
	Code          string `json:"code" v:"required#集群编码不能为空"`
	Name          string `json:"name" v:"required#集群名称不能为空"`
	DataCenter    string `json:"dataCenter"`
	Status        int    `json:"status" d:"1"`
	Sort          int    `json:"sort"`
}

type ClusterSaveRes = IdRes

type ClusterDeleteReq struct {
	g.Meta `path:"/clusters/delete" method:"post" tags:"配置中心" summary:"删除环境集群"`
	Id     int64 `json:"id" v:"required#集群 ID 不能为空"`
}

type ClusterDeleteRes = EmptyRes

type NamespaceItem struct {
	Id                   int64  `json:"id,string"`
	AppId                int64  `json:"appId,string"`
	ClusterId            int64  `json:"clusterId,string"`
	Name                 string `json:"name"`
	Format               string `json:"format"`
	IsPublic             bool   `json:"isPublic"`
	CurrentReleaseId     int64  `json:"currentReleaseId,string"`
	CurrentGrayReleaseId int64  `json:"currentGrayReleaseId,string"`
	DraftVersion         int64  `json:"draftVersion"`
	PublishedVersion     int64  `json:"publishedVersion"`
	HasDraftChanges      bool   `json:"hasDraftChanges"`
	Status               int    `json:"status"`
	Remark               string `json:"remark"`
	UpdatedAt            string `json:"updatedAt"`
}

type NamespaceListReq struct {
	g.Meta    `path:"/namespaces" method:"get" tags:"配置中心" summary:"集群命名空间列表"`
	ClusterId int64 `json:"clusterId" v:"required#集群 ID 不能为空"`
}

type NamespaceListRes struct {
	Items []NamespaceItem `json:"items"`
}

type NamespaceSaveReq struct {
	g.Meta    `path:"/namespaces/save" method:"post" tags:"配置中心" summary:"保存命名空间"`
	Id        int64  `json:"id"`
	ClusterId int64  `json:"clusterId" v:"required#集群 ID 不能为空"`
	Name      string `json:"name" v:"required#命名空间不能为空"`
	Format    string `json:"format" d:"properties"`
	IsPublic  bool   `json:"isPublic"`
	Status    int    `json:"status" d:"1"`
	Remark    string `json:"remark"`
}

type NamespaceSaveRes = IdRes

type NamespaceDeleteReq struct {
	g.Meta `path:"/namespaces/delete" method:"post" tags:"配置中心" summary:"删除命名空间"`
	Id     int64 `json:"id" v:"required#命名空间 ID 不能为空"`
}

type NamespaceDeleteRes = EmptyRes

type NamespaceLinkItem struct {
	Id                  int64  `json:"id,string"`
	TargetClusterId     int64  `json:"targetClusterId,string"`
	SourceNamespaceId   int64  `json:"sourceNamespaceId,string"`
	NamespaceName       string `json:"namespaceName"`
	SourceAppId         string `json:"sourceAppId"`
	SourceAppName       string `json:"sourceAppName"`
	SourceNamespaceName string `json:"sourceNamespaceName"`
	Status              int    `json:"status"`
}

type NamespaceLinkListReq struct {
	g.Meta          `path:"/namespace-links" method:"get" tags:"配置中心" summary:"共享命名空间关联列表"`
	TargetClusterId int64 `json:"targetClusterId" v:"required#目标集群 ID 不能为空"`
}

type NamespaceLinkListRes struct {
	Items []NamespaceLinkItem `json:"items"`
}

type PublicNamespaceListReq struct {
	g.Meta          `path:"/public-namespaces" method:"get" tags:"配置中心" summary:"可关联的公共命名空间"`
	TargetClusterId int64 `json:"targetClusterId" v:"required#目标集群 ID 不能为空"`
}

type PublicNamespaceListRes struct {
	Items []NamespaceLinkItem `json:"items"`
}

type NamespaceLinkSaveReq struct {
	g.Meta            `path:"/namespace-links/save" method:"post" tags:"配置中心" summary:"保存共享命名空间关联"`
	Id                int64  `json:"id"`
	TargetClusterId   int64  `json:"targetClusterId" v:"required#目标集群 ID 不能为空"`
	SourceNamespaceId int64  `json:"sourceNamespaceId" v:"required#源命名空间 ID 不能为空"`
	NamespaceName     string `json:"namespaceName" v:"required#命名空间别名不能为空"`
	Status            int    `json:"status" d:"1"`
}

type NamespaceLinkSaveRes = IdRes

type NamespaceLinkDeleteReq struct {
	g.Meta `path:"/namespace-links/delete" method:"post" tags:"配置中心" summary:"删除共享命名空间关联"`
	Id     int64 `json:"id" v:"required#关联 ID 不能为空"`
}

type NamespaceLinkDeleteRes = EmptyRes

type ConfigItem struct {
	AuditInfo
	Id         int64  `json:"id,string"`
	Key        string `json:"key"`
	Value      string `json:"value"`
	ValueType  string `json:"valueType"`
	IsSecret   bool   `json:"isSecret"`
	HasValue   bool   `json:"hasValue"`
	Status     int    `json:"status"`
	Sort       int    `json:"sort"`
	Remark     string `json:"remark"`
	ChangeType string `json:"changeType"`
}

type ItemListReq struct {
	g.Meta      `path:"/items" method:"get" tags:"配置中心" summary:"命名空间配置项列表"`
	NamespaceId int64 `json:"namespaceId" v:"required#命名空间 ID 不能为空"`
}

type ItemListRes struct {
	Items []ConfigItem `json:"items"`
}

type ItemSaveReq struct {
	g.Meta      `path:"/items/save" method:"post" tags:"配置中心" summary:"保存配置项"`
	Id          int64  `json:"id"`
	NamespaceId int64  `json:"namespaceId" v:"required#命名空间 ID 不能为空"`
	Key         string `json:"key" v:"required#配置键不能为空"`
	Value       string `json:"value"`
	ValueType   string `json:"valueType" d:"string"`
	IsSecret    bool   `json:"isSecret"`
	KeepSecret  bool   `json:"keepSecret"`
	Status      int    `json:"status" d:"1"`
	Sort        int    `json:"sort"`
	Remark      string `json:"remark"`
}

type ItemSaveRes = IdRes

type ItemDeleteReq struct {
	g.Meta      `path:"/items/delete" method:"post" tags:"配置中心" summary:"删除配置项"`
	NamespaceId int64   `json:"namespaceId" v:"required#命名空间 ID 不能为空"`
	Ids         []int64 `json:"ids" v:"required#请选择要删除的配置项"`
}

type ItemDeleteRes = EmptyRes

type ItemStatusReq struct {
	g.Meta `path:"/items/status" method:"post" tags:"配置中心" summary:"修改配置项状态"`
	Ids    []int64 `json:"ids" v:"required#请选择配置项"`
	Status int     `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

type ItemStatusRes = EmptyRes

type ItemSyncTarget struct {
	EnvironmentId     int64  `json:"environmentId,string"`
	EnvironmentCode   string `json:"environmentCode"`
	EnvironmentName   string `json:"environmentName"`
	ClusterId         int64  `json:"clusterId,string"`
	ClusterCode       string `json:"clusterCode"`
	ClusterName       string `json:"clusterName"`
	DataCenter        string `json:"dataCenter"`
	NamespaceId       int64  `json:"namespaceId,string"`
	NamespaceExists   bool   `json:"namespaceExists"`
	Available         bool   `json:"available"`
	UnavailableReason string `json:"unavailableReason"`
}

type ItemSyncTargetListReq struct {
	g.Meta            `path:"/items/sync-targets" method:"get" tags:"配置中心" summary:"配置项同步目标环境列表"`
	SourceNamespaceId int64 `json:"sourceNamespaceId" v:"required#源命名空间 ID 不能为空"`
}

type ItemSyncTargetListRes struct {
	Items []ItemSyncTarget `json:"items"`
}

type ItemSyncReq struct {
	g.Meta            `path:"/items/sync" method:"post" tags:"配置中心" summary:"同步配置项到其他环境草稿"`
	SourceNamespaceId int64   `json:"sourceNamespaceId" v:"required#源命名空间 ID 不能为空"`
	TargetClusterIds  []int64 `json:"targetClusterIds" v:"required#请选择目标环境"`
	ItemIds           []int64 `json:"itemIds"`
	Strategy          string  `json:"strategy" d:"cover" v:"in:cover,ignore#同步策略仅支持 cover 或 ignore"`
}

type ItemSyncRes struct {
	TargetCount  int `json:"targetCount"`
	ChangedCount int `json:"changedCount"`
}

type ImportItem struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	ValueType string `json:"valueType"`
	IsSecret  bool   `json:"isSecret"`
	Remark    string `json:"remark"`
}

type ItemImportReq struct {
	g.Meta      `path:"/items/import" method:"post" tags:"配置中心" summary:"导入配置项"`
	NamespaceId int64        `json:"namespaceId" v:"required#命名空间 ID 不能为空"`
	Items       []ImportItem `json:"items" v:"required#导入内容不能为空"`
	Replace     bool         `json:"replace"`
}

type ItemImportRes struct {
	Count int `json:"count"`
}

type ItemExportReq struct {
	g.Meta      `path:"/items/export" method:"get" tags:"配置中心" summary:"导出配置项"`
	NamespaceId int64 `json:"namespaceId" v:"required#命名空间 ID 不能为空"`
}

type ItemExportRes struct {
	Items []ImportItem `json:"items"`
}

type SearchItem struct {
	AppId        string `json:"appId"`
	AppName      string `json:"appName"`
	Environment  string `json:"environment"`
	Cluster      string `json:"cluster"`
	NamespaceId  int64  `json:"namespaceId,string"`
	Namespace    string `json:"namespace"`
	Key          string `json:"key"`
	Value        string `json:"value"`
	ValueType    string `json:"valueType"`
	IsSecret     bool   `json:"isSecret"`
	LastModified string `json:"lastModified"`
}

type SearchReq struct {
	g.Meta   `path:"/search" method:"get" tags:"配置中心" summary:"跨命名空间搜索配置"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:200"`
	Keyword  string `json:"keyword" v:"required#搜索关键字不能为空"`
	AppId    int64  `json:"appId"`
}

type SearchRes struct {
	Items []SearchItem `json:"items"`
	Total int          `json:"total"`
}

type GrayRule struct {
	IPs    []string            `json:"ips"`
	Labels map[string][]string `json:"labels"`
}

type ReleaseItem struct {
	Id            int64    `json:"id,string"`
	NamespaceId   int64    `json:"namespaceId,string"`
	AppId         string   `json:"appId"`
	AppName       string   `json:"appName"`
	Environment   string   `json:"environment"`
	Cluster       string   `json:"cluster"`
	Namespace     string   `json:"namespace"`
	ReleaseKey    string   `json:"releaseKey"`
	Version       int64    `json:"version"`
	Title         string   `json:"title"`
	Comment       string   `json:"comment"`
	ReleaseType   string   `json:"releaseType"`
	Status        string   `json:"status"`
	RequestedBy   int64    `json:"requestedBy,string"`
	RequestedName string   `json:"requestedName"`
	ReviewedBy    int64    `json:"reviewedBy,string"`
	ReviewedName  string   `json:"reviewedName"`
	ReviewComment string   `json:"reviewComment"`
	GrayRule      GrayRule `json:"grayRule"`
	RequestedAt   string   `json:"requestedAt"`
	ReviewedAt    string   `json:"reviewedAt"`
	PublishedAt   string   `json:"publishedAt"`
}

type ReleaseListReq struct {
	g.Meta        `path:"/releases" method:"get" tags:"配置中心" summary:"发布记录列表"`
	Page          int    `json:"page" d:"1" v:"min:1"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:200"`
	AppId         int64  `json:"appId"`
	EnvironmentId int64  `json:"environmentId"`
	NamespaceId   int64  `json:"namespaceId"`
	Status        string `json:"status"`
	ReleaseType   string `json:"releaseType"`
}

type ReleaseListRes struct {
	Items []ReleaseItem `json:"items"`
	Total int           `json:"total"`
}

type ReleaseDetailReq struct {
	g.Meta `path:"/releases/detail" method:"get" tags:"配置中心" summary:"发布详情与差异"`
	Id     int64 `json:"id" v:"required#发布 ID 不能为空"`
}

type ReleaseDiffItem struct {
	Key       string `json:"key"`
	OldValue  string `json:"oldValue"`
	NewValue  string `json:"newValue"`
	ValueType string `json:"valueType"`
	IsSecret  bool   `json:"isSecret"`
	Change    string `json:"change"`
}

type ReleaseDetailRes struct {
	Release ReleaseItem       `json:"release"`
	Diff    []ReleaseDiffItem `json:"diff"`
}

type PublishReq struct {
	g.Meta               `path:"/releases/publish" method:"post" tags:"配置中心" summary:"提交发布"`
	NamespaceId          int64    `json:"namespaceId" v:"required#命名空间 ID 不能为空"`
	ExpectedDraftVersion int64    `json:"expectedDraftVersion"`
	Title                string   `json:"title" v:"required#发布标题不能为空"`
	Comment              string   `json:"comment"`
	ReleaseType          string   `json:"releaseType" d:"normal"`
	GrayRule             GrayRule `json:"grayRule"`
}

type PublishRes struct {
	Id     int64  `json:"id,string"`
	Status string `json:"status"`
}

type ReviewReq struct {
	g.Meta    `path:"/releases/review" method:"post" tags:"配置中心" summary:"审批发布"`
	ReleaseId int64  `json:"releaseId" v:"required#发布 ID 不能为空"`
	Approve   bool   `json:"approve"`
	Comment   string `json:"comment"`
}

type ReviewRes = EmptyRes

type RollbackReq struct {
	g.Meta    `path:"/releases/rollback" method:"post" tags:"配置中心" summary:"回滚发布版本"`
	ReleaseId int64  `json:"releaseId" v:"required#发布 ID 不能为空"`
	Title     string `json:"title"`
	Comment   string `json:"comment"`
}

type RollbackRes = PublishRes

type StopGrayReq struct {
	g.Meta    `path:"/releases/gray/stop" method:"post" tags:"配置中心" summary:"停止灰度发布"`
	ReleaseId int64 `json:"releaseId" v:"required#发布 ID 不能为空"`
}

type StopGrayRes = EmptyRes

type AccessKeyItem struct {
	APIRoleName string `json:"apiRoleName"`
	APIRoleId   int64  `json:"apiRoleId,string"`
	AuditInfo
	Id              int64    `json:"id,string"`
	AppId           int64    `json:"appId,string"`
	AppCode         string   `json:"appCode"`
	AppName         string   `json:"appName"`
	EnvironmentId   int64    `json:"environmentId,string"`
	EnvironmentCode string   `json:"environmentCode"`
	KeyId           string   `json:"keyId"`
	Name            string   `json:"name"`
	NamespaceScopes []string `json:"namespaceScopes"`
	Status          int      `json:"status"`
	ExpiresAt       string   `json:"expiresAt"`
	LastUsedAt      string   `json:"lastUsedAt"`
}

type AccessKeyListReq struct {
	g.Meta        `path:"/access-keys" method:"get" tags:"配置中心" summary:"接入令牌列表"`
	AppId         int64 `json:"appId"`
	EnvironmentId int64 `json:"environmentId"`
}

type AccessKeyListRes struct {
	Items []AccessKeyItem `json:"items"`
}

type AccessKeyCreateReq struct {
	APIRoleId       int64 `json:"apiRoleId" v:"required|min:1"`
	g.Meta          `path:"/access-keys/create" method:"post" tags:"配置中心" summary:"创建接入令牌"`
	AppId           int64    `json:"appId" v:"required#应用 ID 不能为空"`
	EnvironmentId   int64    `json:"environmentId" v:"required#环境 ID 不能为空"`
	Name            string   `json:"name" v:"required#令牌名称不能为空"`
	NamespaceScopes []string `json:"namespaceScopes"`
	ExpiresAt       string   `json:"expiresAt"`
}

type AccessKeyCreateRes struct {
	Item  AccessKeyItem `json:"item"`
	Token string        `json:"token"`
}

type AccessKeyStatusReq struct {
	g.Meta `path:"/access-keys/status" method:"post" tags:"配置中心" summary:"修改接入令牌状态"`
	Ids    []int64 `json:"ids" v:"required#请选择接入令牌"`
	Status int     `json:"status" v:"in:1,2#令牌状态无效"`
}

type AccessKeyStatusRes = EmptyRes

type AccessKeyDeleteReq struct {
	g.Meta `path:"/access-keys/delete" method:"post" tags:"配置中心" summary:"删除接入令牌"`
	Ids    []int64 `json:"ids" v:"required#请选择接入令牌"`
}

type AccessKeyDeleteRes = EmptyRes

type InstanceItem struct {
	Id              int64             `json:"id,string"`
	AppId           int64             `json:"appId,string"`
	AppCode         string            `json:"appCode"`
	EnvironmentCode string            `json:"environmentCode"`
	ClusterName     string            `json:"clusterName"`
	DataCenter      string            `json:"dataCenter"`
	NamespaceName   string            `json:"namespaceName"`
	KeyId           string            `json:"keyId"`
	ClientIp        string            `json:"clientIp"`
	Labels          map[string]string `json:"labels"`
	ReleaseKey      string            `json:"releaseKey"`
	LastSeenAt      string            `json:"lastSeenAt"`
}

type InstanceListReq struct {
	g.Meta        `path:"/instances" method:"get" tags:"配置中心" summary:"客户端实例列表"`
	Page          int    `json:"page" d:"1" v:"min:1"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:200"`
	AppId         int64  `json:"appId"`
	EnvironmentId int64  `json:"environmentId"`
	Keyword       string `json:"keyword"`
}

type InstanceListRes struct {
	Items []InstanceItem `json:"items"`
	Total int            `json:"total"`
}

type AccessKeyBindRoleReq struct {
	g.Meta    `path:"/access-keys/bind-role" method:"post" tags:"配置中心" summary:"绑定接入令牌的角色，绑定后不允许退回旧接入方式"`
	Id        int64 `json:"id" v:"required|min:1"`
	APIRoleId int64 `json:"apiRoleId" v:"required|min:1"`
}
type AccessKeyBindRoleRes = EmptyRes
