package system

type OpenAPIScope struct {
	ConfigAppId         int64    `json:"configAppId,string"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId,string"`
	NamespaceScopes     []string `json:"namespaceScopes"`
	JobId               int64    `json:"jobId,string"`
}

// OpenAPIScopeNames 是业务范围里各对象的名称，页面回显已选项用。
type OpenAPIScopeNames struct {
	ConfigAppName         string `json:"configAppName"`
	ConfigEnvironmentName string `json:"configEnvironmentName"`
	JobName               string `json:"jobName"`
}

type OpenAPIScopeInput struct {
	ConfigAppId         int64    `json:"configAppId" v:"min:0#openapi.config_app_invalid"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId" v:"min:0#openapi.config_environment_invalid"`
	NamespaceScopes     []string `json:"namespaceScopes" v:"max-length:100|foreach|length:0,128#openapi.namespace_scopes_too_many||openapi.namespace_scope_too_long"`
	JobId               int64    `json:"jobId" v:"min:0#openapi.job_id_invalid"`
}

// OpenAPIPermission 是代码目录里的一个开放接口，以及它在本租户的注册情况。
type OpenAPIPermission struct {
	ServiceName string `json:"serviceName"`
	Registered  bool   `json:"registered"`
	Enabled     bool   `json:"enabled"`
	Code        string `json:"code"`
	Service     string `json:"service"`
	Name        string `json:"name"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	Credential  string `json:"credential"`
}
