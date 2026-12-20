package v1

type GrayRule struct {
	IPs    []string            `json:"ips" v:"max-length:200|foreach|length:0,64#config_center.gray_ip_limit||config_center.gray_ip_too_long"`
	Labels map[string][]string `json:"labels"`
}

type Item struct {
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

type DiffItem struct {
	Key       string `json:"key"`
	OldValue  string `json:"oldValue"`
	NewValue  string `json:"newValue"`
	ValueType string `json:"valueType"`
	IsSecret  bool   `json:"isSecret"`
	Change    string `json:"change"`
}
