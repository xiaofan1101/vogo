package v1

type Fields struct {
	TargetClusterId   int64  `json:"targetClusterId" v:"required#config_center.target_cluster_id_required"`
	SourceNamespaceId int64  `json:"sourceNamespaceId" v:"required#config_center.source_namespace_id_required"`
	NamespaceName     string `json:"namespaceName" v:"required|max-length:128#config_center.namespace_alias_required|config_center.namespace_alias_too_long"`
	Status            int    `json:"status" d:"1"`
}
