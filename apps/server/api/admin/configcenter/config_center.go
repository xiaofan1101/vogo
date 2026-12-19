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
	g.Meta        `path:"/apps" method:"get" tags:"配置中心" summary:"配置应用列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:200#common.page_size_too_small|common.page_size_max_200"`
	Keyword       string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status        *int   `json:"status"`
}

type AppListRes struct {
	Items []AppItem `json:"items"`
	Total int       `json:"total"`
}

type AppSaveReq struct {
	g.Meta      `path:"/apps/save" method:"post" tags:"配置中心" summary:"保存配置应用"`
	Id          int64  `json:"id"`
	AppId       string `json:"appId" v:"required|max-length:64#config_center.app_code_required|config_center.app_code_too_long"`
	Name        string `json:"name" v:"required|max-length:128#config_center.app_name_required|config_center.app_name_too_long"`
	Owner       string `json:"owner" v:"max-length:128#config_center.app_owner_too_long"`
	Description string `json:"description" v:"max-length:2000#config_center.app_description_too_long"`
	Status      int    `json:"status" d:"1"`
}

type AppSaveRes = IdRes

type AppDeleteReq struct {
	g.Meta `path:"/apps/delete" method:"post" tags:"配置中心" summary:"删除配置应用"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#config_center.app_select_required|common.batch_limit"`
}

type AppDeleteRes = EmptyRes

type AppStatusReq struct {
	g.Meta `path:"/apps/status" method:"post" tags:"配置中心" summary:"修改配置应用状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#config_center.app_select_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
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
	AppId  int64 `json:"appId" v:"required#config_center.app_id_required"`
}

type EnvironmentListRes struct {
	Items []EnvironmentItem `json:"items"`
}

type EnvironmentSaveReq struct {
	g.Meta          `path:"/environments/save" method:"post" tags:"配置中心" summary:"保存应用环境"`
	Id              int64  `json:"id"`
	AppId           int64  `json:"appId" v:"required#config_center.app_id_required"`
	Code            string `json:"code" v:"required|max-length:32#config_center.environment_code_required|config_center.environment_code_too_long"`
	Name            string `json:"name" v:"required|max-length:64#config_center.environment_name_required|config_center.environment_name_too_long"`
	RequireApproval bool   `json:"requireApproval"`
	Status          int    `json:"status" d:"1"`
	Sort            int    `json:"sort"`
}

type EnvironmentSaveRes = IdRes

type EnvironmentDeleteReq struct {
	g.Meta `path:"/environments/delete" method:"post" tags:"配置中心" summary:"删除应用环境"`
	Id     int64 `json:"id" v:"required#config_center.environment_id_required"`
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
	EnvironmentId int64 `json:"environmentId" v:"required#config_center.environment_id_required"`
}

type ClusterListRes struct {
	Items []ClusterItem `json:"items"`
}

type ClusterSaveReq struct {
	g.Meta        `path:"/clusters/save" method:"post" tags:"配置中心" summary:"保存环境集群"`
	Id            int64  `json:"id"`
	EnvironmentId int64  `json:"environmentId" v:"required#config_center.environment_id_required"`
	Code          string `json:"code" v:"required|max-length:64#config_center.cluster_code_required|config_center.cluster_code_too_long"`
	Name          string `json:"name" v:"required|max-length:128#config_center.cluster_name_required|config_center.cluster_name_too_long"`
	DataCenter    string `json:"dataCenter" v:"max-length:64#config_center.data_center_too_long"`
	Status        int    `json:"status" d:"1"`
	Sort          int    `json:"sort"`
}

type ClusterSaveRes = IdRes

type ClusterDeleteReq struct {
	g.Meta `path:"/clusters/delete" method:"post" tags:"配置中心" summary:"删除环境集群"`
	Id     int64 `json:"id" v:"required#config_center.cluster_id_required"`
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
	ClusterId int64 `json:"clusterId" v:"required#config_center.cluster_id_required"`
}

type NamespaceListRes struct {
	Items []NamespaceItem `json:"items"`
}

type NamespaceSaveReq struct {
	g.Meta    `path:"/namespaces/save" method:"post" tags:"配置中心" summary:"保存命名空间"`
	Id        int64  `json:"id"`
	ClusterId int64  `json:"clusterId" v:"required#config_center.cluster_id_required"`
	Name      string `json:"name" v:"required|max-length:128#config_center.namespace_name_required|config_center.namespace_name_too_long"`
	Format    string `json:"format" d:"properties" v:"max-length:16#config_center.namespace_format_invalid"`
	IsPublic  bool   `json:"isPublic"`
	Status    int    `json:"status" d:"1"`
	Remark    string `json:"remark" v:"max-length:500#config_center.namespace_remark_too_long"`
}

type NamespaceSaveRes = IdRes

type NamespaceDeleteReq struct {
	g.Meta `path:"/namespaces/delete" method:"post" tags:"配置中心" summary:"删除命名空间"`
	Id     int64 `json:"id" v:"required#config_center.namespace_id_required"`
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
	TargetClusterId int64 `json:"targetClusterId" v:"required#config_center.target_cluster_id_required"`
}

type NamespaceLinkListRes struct {
	Items []NamespaceLinkItem `json:"items"`
}

type PublicNamespaceListReq struct {
	g.Meta          `path:"/public-namespaces" method:"get" tags:"配置中心" summary:"可关联的公共命名空间"`
	TargetClusterId int64 `json:"targetClusterId" v:"required#config_center.target_cluster_id_required"`
}

type PublicNamespaceListRes struct {
	Items []NamespaceLinkItem `json:"items"`
}

type NamespaceLinkSaveReq struct {
	g.Meta            `path:"/namespace-links/save" method:"post" tags:"配置中心" summary:"保存共享命名空间关联"`
	Id                int64  `json:"id"`
	TargetClusterId   int64  `json:"targetClusterId" v:"required#config_center.target_cluster_id_required"`
	SourceNamespaceId int64  `json:"sourceNamespaceId" v:"required#config_center.source_namespace_id_required"`
	NamespaceName     string `json:"namespaceName" v:"required|max-length:128#config_center.namespace_alias_required|config_center.namespace_alias_too_long"`
	Status            int    `json:"status" d:"1"`
}

type NamespaceLinkSaveRes = IdRes

type NamespaceLinkDeleteReq struct {
	g.Meta `path:"/namespace-links/delete" method:"post" tags:"配置中心" summary:"删除共享命名空间关联"`
	Id     int64 `json:"id" v:"required#config_center.link_id_required"`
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
	Remark     string `json:"remark"`
	ChangeType string `json:"changeType"`
}

type ItemListReq struct {
	g.Meta        `path:"/items" method:"get" tags:"配置中心" summary:"命名空间配置项列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	NamespaceId   int64  `json:"namespaceId" v:"required#config_center.namespace_id_required"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:200#common.page_size_too_small|common.page_size_max_200"`
}

type ItemListRes struct {
	Items []ConfigItem `json:"items"`
	Total int          `json:"total"`
}

type ItemSaveReq struct {
	g.Meta      `path:"/items/save" method:"post" tags:"配置中心" summary:"保存配置项"`
	Id          int64  `json:"id"`
	NamespaceId int64  `json:"namespaceId" v:"required#config_center.namespace_id_required"`
	Key         string `json:"key" v:"required|max-length:256#config_center.item_key_required|config_center.item_key_too_long"`
	Value       string `json:"value" v:"max-length:65536#config_center.item_value_too_long"`
	ValueType   string `json:"valueType" d:"string" v:"max-length:16#config_center.item_value_type_invalid"`
	IsSecret    bool   `json:"isSecret"`
	KeepSecret  bool   `json:"keepSecret"`
	Status      int    `json:"status" d:"1"`
	Remark      string `json:"remark" v:"max-length:500#config_center.item_remark_too_long"`
}

type ItemSaveRes = IdRes

type ItemDeleteReq struct {
	g.Meta      `path:"/items/delete" method:"post" tags:"配置中心" summary:"删除配置项"`
	NamespaceId int64   `json:"namespaceId" v:"required#config_center.namespace_id_required"`
	Ids         []int64 `json:"ids" v:"required|max-length:100#config_center.item_delete_select_required|common.batch_limit"`
}

type ItemDeleteRes = EmptyRes

type ItemStatusReq struct {
	g.Meta `path:"/items/status" method:"post" tags:"配置中心" summary:"修改配置项状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#config_center.item_select_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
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
	SourceNamespaceId int64 `json:"sourceNamespaceId" v:"required#config_center.source_namespace_id_required"`
}

type ItemSyncTargetListRes struct {
	Items []ItemSyncTarget `json:"items"`
}

type ItemSyncReq struct {
	g.Meta            `path:"/items/sync" method:"post" tags:"配置中心" summary:"同步配置项到其他环境草稿"`
	SourceNamespaceId int64   `json:"sourceNamespaceId" v:"required#config_center.source_namespace_id_required"`
	TargetClusterIds  []int64 `json:"targetClusterIds" v:"required|max-length:100#config_center.sync_target_required|config_center.sync_target_limit"`
	ItemIds           []int64 `json:"itemIds" v:"max-length:5000#config_center.sync_item_limit" dc:"为空表示同步全部配置项；一个命名空间最多 5000 个配置项"`
	Strategy          string  `json:"strategy" d:"cover" v:"in:cover,ignore#config_center.sync_strategy_invalid"`
}

type ItemSyncRes struct {
	TargetCount  int `json:"targetCount"`
	ChangedCount int `json:"changedCount"`
}

type ImportItem struct {
	Key       string `json:"key" v:"max-length:256#config_center.item_key_too_long"`
	Value     string `json:"value" v:"max-length:65536#config_center.item_value_too_long"`
	ValueType string `json:"valueType" v:"max-length:16#config_center.item_value_type_invalid"`
	IsSecret  bool   `json:"isSecret"`
	Remark    string `json:"remark" v:"max-length:500#config_center.item_remark_too_long"`
}

type ItemImportReq struct {
	g.Meta      `path:"/items/import" method:"post" tags:"配置中心" summary:"导入配置项"`
	NamespaceId int64        `json:"namespaceId" v:"required#config_center.namespace_id_required"`
	Items       []ImportItem `json:"items" v:"required|max-length:2000#config_center.import_items_required|config_center.import_limit"`
	Replace     bool         `json:"replace"`
}

type ItemImportRes struct {
	Count int `json:"count"`
}

type ItemExportReq struct {
	g.Meta      `path:"/items/export" method:"get" tags:"配置中心" summary:"导出配置项"`
	NamespaceId int64 `json:"namespaceId" v:"required#config_center.namespace_id_required"`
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
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:200#common.page_size_too_small|common.page_size_max_200"`
	Keyword  string `json:"keyword" v:"required|max-length:100#config_center.search_keyword_required|common.keyword_too_long"`
	AppId    int64  `json:"appId"`
}

type SearchRes struct {
	Items []SearchItem `json:"items"`
	Total int          `json:"total"`
}

type GrayRule struct {
	IPs    []string            `json:"ips" v:"max-length:200|foreach|length:0,64#config_center.gray_ip_limit||config_center.gray_ip_too_long"`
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
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:200#common.page_size_too_small|common.page_size_max_200"`
	AppId         int64  `json:"appId"`
	EnvironmentId int64  `json:"environmentId"`
	NamespaceId   int64  `json:"namespaceId"`
	Status        string `json:"status" v:"max-length:16#config_center.release_status_invalid"`
	ReleaseType   string `json:"releaseType" v:"max-length:16#config_center.release_type_invalid"`
}

type ReleaseListRes struct {
	Items                []ReleaseItem `json:"items"`
	Total                int           `json:"total"`
	RetainedPerNamespace int           `json:"retainedPerNamespace" dc:"每个命名空间保留的已发布记录条数，更早的自动清理后不能再回滚"`
}

type ReleaseDetailReq struct {
	g.Meta `path:"/releases/detail" method:"get" tags:"配置中心" summary:"发布详情与差异"`
	Id     int64 `json:"id" v:"required#config_center.release_id_required"`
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
	NamespaceId          int64    `json:"namespaceId" v:"required#config_center.namespace_id_required"`
	ExpectedDraftVersion int64    `json:"expectedDraftVersion"`
	Title                string   `json:"title" v:"required|max-length:128#config_center.release_title_required|config_center.release_title_too_long"`
	Comment              string   `json:"comment" v:"max-length:1000#config_center.release_comment_too_long"`
	ReleaseType          string   `json:"releaseType" d:"normal" v:"max-length:16#config_center.release_type_unsupported"`
	GrayRule             GrayRule `json:"grayRule"`
}

type PublishRes struct {
	Id     int64  `json:"id,string"`
	Status string `json:"status"`
}

type ReviewReq struct {
	g.Meta    `path:"/releases/review" method:"post" tags:"配置中心" summary:"审批发布"`
	ReleaseId int64  `json:"releaseId" v:"required#config_center.release_id_required"`
	Approve   bool   `json:"approve"`
	Comment   string `json:"comment" v:"max-length:1000#config_center.review_comment_too_long"`
}

type ReviewRes = EmptyRes

type RollbackReq struct {
	g.Meta    `path:"/releases/rollback" method:"post" tags:"配置中心" summary:"回滚发布版本"`
	ReleaseId int64  `json:"releaseId" v:"required#config_center.release_id_required"`
	Title     string `json:"title" v:"max-length:128#config_center.release_title_too_long"`
	Comment   string `json:"comment" v:"max-length:1000#config_center.release_comment_too_long"`
}

type RollbackRes = PublishRes

type StopGrayReq struct {
	g.Meta    `path:"/releases/gray/stop" method:"post" tags:"配置中心" summary:"停止灰度发布"`
	ReleaseId int64 `json:"releaseId" v:"required#config_center.release_id_required"`
}

type StopGrayRes = EmptyRes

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
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:200#common.page_size_too_small|common.page_size_max_200"`
	AppId         int64  `json:"appId"`
	EnvironmentId int64  `json:"environmentId"`
	Keyword       string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	ExactTotal    bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type InstanceListRes struct {
	Items       []InstanceItem `json:"items"`
	Total       int            `json:"total"`
	TotalCapped bool           `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}
