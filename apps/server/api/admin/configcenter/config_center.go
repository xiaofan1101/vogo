package configcenter

type IdRes struct {
	Id int64 `json:"id,string"`
}

type EmptyRes struct{}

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
