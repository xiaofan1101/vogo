package system

type OpenAPIScope struct {
	JobId int64 `json:"jobId,string"`
}

// OpenAPIScopeNames 是业务范围里各对象的名称，页面回显已选项用。
type OpenAPIScopeNames struct {
	JobName string `json:"jobName"`
}

type OpenAPIScopeInput struct {
	JobId int64 `json:"jobId" v:"min:0#openapi.job_id_invalid"`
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
