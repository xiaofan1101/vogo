package v1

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
