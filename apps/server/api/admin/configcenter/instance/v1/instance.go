package v1

type Item struct {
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
