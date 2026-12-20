package system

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
