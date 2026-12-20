package system

type OpenAPIScope struct {
	ConfigAppId         int64    `json:"configAppId,string"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId,string"`
	NamespaceScopes     []string `json:"namespaceScopes"`
	JobId               int64    `json:"jobId,string"`
}

type OpenAPIScopeInput struct {
	ConfigAppId         int64    `json:"configAppId" v:"min:0#openapi.config_app_invalid"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId" v:"min:0#openapi.config_environment_invalid"`
	NamespaceScopes     []string `json:"namespaceScopes" v:"max-length:100|foreach|length:0,128#openapi.namespace_scopes_too_many||openapi.namespace_scope_too_long"`
	JobId               int64    `json:"jobId" v:"min:0#openapi.job_id_invalid"`
}
